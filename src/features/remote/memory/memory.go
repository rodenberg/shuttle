// Package memory is a FileSystem held in memory, which can fail on command.
// The transfer engine tests use it to drop a connection at byte N, refuse a
// rename or report a wrong size.
package memory

import (
	"bytes"
	"context"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// Faults makes operations fail on purpose.
type Faults struct {
	// FailReadAfter drops reads after this many bytes, when above zero.
	FailReadAfter int64
	// FailWriteAfter drops writes after this many bytes, when above zero.
	FailWriteAfter int64
	// RefuseRename fails every rename.
	RefuseRename bool
	// WrongSize makes Commit report one byte more than written.
	WrongSize bool
	// FailDial is returned by the dialer.
	FailDial error
	// FailWith is the error of the injected failures; connectionLost when nil.
	FailWith error
	// Times limits how many times the read and write faults happen; 0 is
	// always.
	Times int
}

type node struct {
	folder   bool
	content  []byte
	modified time.Time
	mode     uint32
	// contentMD5 is what Stat states as the MD5 of the content, when set.
	contentMD5 string
}

// FileSystem keeps files in a map. It is safe for concurrent use.
type FileSystem struct {
	mutex        sync.Mutex
	nodes        map[string]*node
	faults       Faults
	faultsUsed   int
	atomic       bool
	capabilities domain.Capabilities
	closed       bool
}

// New returns an empty file system with a root folder.
func New() *FileSystem {
	return &FileSystem{
		nodes:        map[string]*node{"/": {folder: true, modified: time.Now()}},
		capabilities: domain.Capabilities{Rename: true, Permissions: true, ResumeUploads: true, SetModifiedTime: true, ServerSideCopy: true},
	}
}

// SetFaults replaces the faults.
func (fileSystem *FileSystem) SetFaults(faults Faults) {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	fileSystem.faults = faults
	fileSystem.faultsUsed = 0
}

// SetAtomic makes writes replace files only on commit, as S3.
func (fileSystem *FileSystem) SetAtomic(atomic bool) {
	fileSystem.atomic = atomic
}

// AtomicWrites tells whether writes are atomic.
func (fileSystem *FileSystem) AtomicWrites() bool {
	return fileSystem.atomic
}

// Put stores a file, creating its folders.
func (fileSystem *FileSystem) Put(path string, content []byte, modified time.Time) {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	fileSystem.makeParents(remote.Clean(path))
	fileSystem.nodes[remote.Clean(path)] = &node{content: append([]byte{}, content...), modified: modified, mode: 0o644}
}

// SetContentMD5 makes Stat state an MD5 for a file, right or wrong, as an S3
// server does for single-part objects.
func (fileSystem *FileSystem) SetContentMD5(path string, contentMD5 string) {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	if stored, found := fileSystem.nodes[remote.Clean(path)]; found {
		stored.contentMD5 = contentMD5
	}
}

// Content returns a stored file.
func (fileSystem *FileSystem) Content(path string) ([]byte, bool) {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	stored, found := fileSystem.nodes[remote.Clean(path)]
	if !found || stored.folder {
		return nil, false
	}
	return append([]byte{}, stored.content...), true
}

// Paths lists every stored path, sorted.
func (fileSystem *FileSystem) Paths() []string {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	paths := []string{}
	for path := range fileSystem.nodes {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// Dialer returns a dialer that always hands out this file system, as if
// every connection reached the same server.
func (fileSystem *FileSystem) Dialer() remote.Dialer {
	return remote.DialerFunc(func(context.Context, domain.Connection, remote.Environment) (remote.FileSystem, error) {
		fileSystem.mutex.Lock()
		failure := fileSystem.faults.FailDial
		fileSystem.mutex.Unlock()
		if failure != nil {
			return nil, failure
		}
		return &handle{FileSystem: fileSystem}, nil
	})
}

// handle lets several "connections" share the file system while each can be
// closed on its own.
type handle struct {
	*FileSystem
}

func (*handle) Close() error { return nil }

func (fileSystem *FileSystem) makeParents(path string) {
	for parent := remote.Parent(path); ; parent = remote.Parent(parent) {
		if _, found := fileSystem.nodes[parent]; !found {
			fileSystem.nodes[parent] = &node{folder: true, modified: time.Now(), mode: 0o755}
		}
		if parent == "/" {
			return
		}
	}
}

// Capabilities of the memory file system.
func (fileSystem *FileSystem) Capabilities() domain.Capabilities { return fileSystem.capabilities }

// Info of the memory file system.
func (*FileSystem) Info() remote.Info { return remote.Info{Security: "memory", HomePath: "/"} }

// List returns the children of a folder.
func (fileSystem *FileSystem) List(_ context.Context, path string, _ string) (domain.Listing, error) {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	folder := remote.Clean(path)
	stored, found := fileSystem.nodes[folder]
	if !found {
		return domain.Listing{}, notFound(folder)
	}
	if !stored.folder {
		return domain.Listing{}, failures.New(failures.KindInvalidInput, folder+" is not a folder")
	}
	entries := []domain.Entry{}
	for candidate, child := range fileSystem.nodes {
		if candidate == folder || remote.Parent(candidate) != folder {
			continue
		}
		entries = append(entries, entryOf(candidate, child))
	}
	sort.Slice(entries, func(first, second int) bool { return entries[first].Name < entries[second].Name })
	return domain.Listing{Path: folder, Entries: entries, FreeSpace: -1}, nil
}

func entryOf(path string, stored *node) domain.Entry {
	entry := domain.Entry{Name: remote.Base(path), Path: path, Kind: domain.EntryFile, Size: int64(len(stored.content)), ModifiedAt: stored.modified, Hidden: strings.HasPrefix(remote.Base(path), ".")}
	entry.ContentMD5 = stored.contentMD5
	if stored.folder {
		entry.Kind = domain.EntryFolder
		entry.Size = 0
	}
	return entry
}

// Stat describes one entry.
func (fileSystem *FileSystem) Stat(_ context.Context, path string) (domain.Entry, error) {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	stored, found := fileSystem.nodes[remote.Clean(path)]
	if !found {
		return domain.Entry{}, notFound(path)
	}
	return entryOf(remote.Clean(path), stored), nil
}

// OpenRead reads a file from an offset.
func (fileSystem *FileSystem) OpenRead(_ context.Context, path string, offset int64) (io.ReadCloser, error) {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	stored, found := fileSystem.nodes[remote.Clean(path)]
	if !found || stored.folder {
		return nil, notFound(path)
	}
	if offset > int64(len(stored.content)) {
		offset = int64(len(stored.content))
	}
	content := append([]byte{}, stored.content[offset:]...)
	var reader io.Reader = bytes.NewReader(content)
	if limit := fileSystem.faults.FailReadAfter; limit > 0 && fileSystem.useFault() {
		reader = &failingReader{reader: reader, remaining: limit, failure: fileSystem.failure()}
	}
	return io.NopCloser(reader), nil
}

func (fileSystem *FileSystem) useFault() bool {
	if fileSystem.faults.Times > 0 && fileSystem.faultsUsed >= fileSystem.faults.Times {
		return false
	}
	fileSystem.faultsUsed++
	return true
}

func (fileSystem *FileSystem) failure() error {
	if fileSystem.faults.FailWith != nil {
		return fileSystem.faults.FailWith
	}
	return failures.New(failures.KindConnectionLost, "The connection dropped")
}

type failingReader struct {
	reader    io.Reader
	remaining int64
	failure   error
}

func (reader *failingReader) Read(buffer []byte) (int, error) {
	if reader.remaining <= 0 {
		return 0, reader.failure
	}
	if int64(len(buffer)) > reader.remaining {
		buffer = buffer[:reader.remaining]
	}
	count, err := reader.reader.Read(buffer)
	reader.remaining -= int64(count)
	return count, err
}

// OpenWrite writes a file from an offset.
func (fileSystem *FileSystem) OpenWrite(_ context.Context, path string, offset int64, options remote.WriteOptions) (remote.Writer, error) {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	cleaned := remote.Clean(path)
	if parent, found := fileSystem.nodes[remote.Parent(cleaned)]; !found || !parent.folder {
		return nil, notFound(remote.Parent(cleaned))
	}
	existing := []byte{}
	if stored, found := fileSystem.nodes[cleaned]; found && !stored.folder && offset > 0 {
		if offset > int64(len(stored.content)) {
			offset = int64(len(stored.content))
		}
		existing = append(existing, stored.content[:offset]...)
	}
	writer := &memoryWriter{fileSystem: fileSystem, path: cleaned, buffer: bytes.NewBuffer(existing), atomic: fileSystem.atomic}
	if limit := fileSystem.faults.FailWriteAfter; limit > 0 && fileSystem.useFault() {
		writer.failAfter = limit
		writer.failure = fileSystem.failure()
	}
	if !writer.atomic {
		fileSystem.nodes[cleaned] = &node{content: append([]byte{}, existing...), modified: time.Now(), mode: 0o644}
	}
	return writer, nil
}

type memoryWriter struct {
	fileSystem *FileSystem
	path       string
	buffer     *bytes.Buffer
	atomic     bool
	failAfter  int64
	written    int64
	failure    error
}

func (writer *memoryWriter) Write(data []byte) (int, error) {
	if writer.failAfter > 0 && writer.written+int64(len(data)) > writer.failAfter {
		allowed := writer.failAfter - writer.written
		if allowed > 0 {
			writer.write(data[:allowed])
		}
		return int(max(allowed, 0)), writer.failure
	}
	writer.write(data)
	return len(data), nil
}

func (writer *memoryWriter) write(data []byte) {
	writer.buffer.Write(data)
	writer.written += int64(len(data))
	if !writer.atomic {
		writer.fileSystem.mutex.Lock()
		writer.fileSystem.nodes[writer.path] = &node{content: append([]byte{}, writer.buffer.Bytes()...), modified: time.Now(), mode: 0o644}
		writer.fileSystem.mutex.Unlock()
	}
}

func (writer *memoryWriter) Commit(context.Context) (remote.Stored, error) {
	writer.fileSystem.mutex.Lock()
	defer writer.fileSystem.mutex.Unlock()
	writer.fileSystem.nodes[writer.path] = &node{content: append([]byte{}, writer.buffer.Bytes()...), modified: time.Now(), mode: 0o644}
	size := int64(writer.buffer.Len())
	if writer.fileSystem.faults.WrongSize {
		size++
	}
	return remote.Stored{Size: size}, nil
}

func (writer *memoryWriter) Abort(_ context.Context, keep bool) error {
	if keep || writer.atomic {
		return nil
	}
	writer.fileSystem.mutex.Lock()
	defer writer.fileSystem.mutex.Unlock()
	delete(writer.fileSystem.nodes, writer.path)
	return nil
}

// MakeFolder creates a folder and its parents.
func (fileSystem *FileSystem) MakeFolder(_ context.Context, path string) error {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	cleaned := remote.Clean(path)
	if existing, found := fileSystem.nodes[cleaned]; found {
		if existing.folder {
			return nil
		}
		return failures.New(failures.KindConflict, cleaned+" already exists")
	}
	fileSystem.makeParents(cleaned)
	fileSystem.nodes[cleaned] = &node{folder: true, modified: time.Now(), mode: 0o755}
	return nil
}

// Rename moves an entry and its content.
func (fileSystem *FileSystem) Rename(_ context.Context, from string, to string) error {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	if fileSystem.faults.RefuseRename {
		return failures.New(failures.KindPermissionDenied, "The server refused the rename")
	}
	from, to = remote.Clean(from), remote.Clean(to)
	if _, found := fileSystem.nodes[from]; !found {
		return notFound(from)
	}
	moved := map[string]*node{}
	for path, stored := range fileSystem.nodes {
		if relative, inside := remote.Relative(from, path); inside {
			moved[remote.Join(to, relative)] = stored
			delete(fileSystem.nodes, path)
		}
	}
	fileSystem.makeParents(to)
	for path, stored := range moved {
		fileSystem.nodes[path] = stored
	}
	return nil
}

// Remove deletes a file or an empty folder.
func (fileSystem *FileSystem) Remove(_ context.Context, path string) error {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	cleaned := remote.Clean(path)
	stored, found := fileSystem.nodes[cleaned]
	if !found {
		return notFound(cleaned)
	}
	if stored.folder {
		for candidate := range fileSystem.nodes {
			if candidate != cleaned && remote.Parent(candidate) == cleaned {
				return failures.New(failures.KindConflict, cleaned+" is not empty")
			}
		}
	}
	delete(fileSystem.nodes, cleaned)
	return nil
}

// SetModifiedTime sets the date of an entry.
func (fileSystem *FileSystem) SetModifiedTime(_ context.Context, path string, modified time.Time) error {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	stored, found := fileSystem.nodes[remote.Clean(path)]
	if !found {
		return notFound(path)
	}
	stored.modified = modified
	return nil
}

// SetPermissions records a mode.
func (fileSystem *FileSystem) SetPermissions(_ context.Context, path string, mode uint32, _ bool) error {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	stored, found := fileSystem.nodes[remote.Clean(path)]
	if !found {
		return notFound(path)
	}
	stored.mode = mode
	return nil
}

// Copy duplicates a file.
func (fileSystem *FileSystem) Copy(_ context.Context, from string, to string) error {
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	stored, found := fileSystem.nodes[remote.Clean(from)]
	if !found || stored.folder {
		return notFound(from)
	}
	fileSystem.makeParents(remote.Clean(to))
	fileSystem.nodes[remote.Clean(to)] = &node{content: append([]byte{}, stored.content...), modified: stored.modified, mode: stored.mode}
	return nil
}

// Close marks the file system closed.
func (fileSystem *FileSystem) Close() error {
	fileSystem.closed = true
	return nil
}

func notFound(path string) error {
	return failures.New(failures.KindNotFound, path+" does not exist")
}
