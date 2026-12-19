package sftp

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// keepAliveRequest is the request OpenSSH clients send to keep a session
// open; servers answer it even when they do not know it.
const keepAliveRequest = "keepalive@openssh.com"

// fileSystem is one SFTP session. The sftp client is safe for concurrent
// use, so listings and transfers may share it.
type fileSystem struct {
	client      *sftp.Client
	sshClient   *ssh.Client
	jumpClient  *ssh.Client
	posixRename bool
	statVFS     bool
	logger      remote.Logger
	info        remote.Info
}

// Capabilities of an SFTP server.
func (fileSystem *fileSystem) Capabilities() domain.Capabilities {
	return domain.Capabilities{
		Permissions:     true,
		Rename:          true,
		ResumeUploads:   true,
		FreeSpace:       fileSystem.statVFS,
		SetModifiedTime: true,
	}
}

// Info describes the connection.
func (fileSystem *fileSystem) Info() remote.Info {
	return fileSystem.info
}

// List reads a folder in one page.
func (fileSystem *fileSystem) List(ctx context.Context, path string, _ string) (domain.Listing, error) {
	fileSystem.log(remote.LogOut, "LIST "+path)
	informations, err := fileSystem.client.ReadDirContext(ctx, path)
	if err != nil {
		if ctx.Err() != nil {
			return domain.Listing{}, ctx.Err()
		}
		return domain.Listing{}, translate(err, path)
	}
	entries := make([]domain.Entry, 0, len(informations))
	for _, information := range informations {
		if information.Name() == "." || information.Name() == ".." {
			continue
		}
		entries = append(entries, fileSystem.entryOf(remote.Join(path, information.Name()), information))
	}
	fileSystem.log(remote.LogIn, itoa(len(entries))+" entries")
	free := int64(-1)
	if fileSystem.statVFS {
		if space, err := fileSystem.FreeSpace(ctx, path); err == nil {
			free = space
		}
	}
	return domain.Listing{Path: path, Entries: entries, FreeSpace: free}, nil
}

// Stat describes one entry, without following a link.
func (fileSystem *fileSystem) Stat(_ context.Context, path string) (domain.Entry, error) {
	information, err := fileSystem.client.Lstat(path)
	if err != nil {
		return domain.Entry{}, translate(err, path)
	}
	return fileSystem.entryOf(remote.Clean(path), information), nil
}

// OpenRead opens a file at an offset.
func (fileSystem *fileSystem) OpenRead(_ context.Context, path string, offset int64) (io.ReadCloser, error) {
	fileSystem.log(remote.LogOut, "OPEN "+path+" for reading at "+itoa64(offset))
	file, err := fileSystem.client.Open(path)
	if err != nil {
		return nil, translate(err, path)
	}
	if offset > 0 {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			file.Close()
			return nil, translate(err, path)
		}
	}
	return &reader{file: file, path: path}, nil
}

// reader translates the errors of a remote file into failures.
type reader struct {
	file *sftp.File
	path string
}

func (reader *reader) Read(buffer []byte) (int, error) {
	count, err := reader.file.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		return count, translate(err, reader.path)
	}
	return count, err
}

// WriteTo lets io.Copy use the concurrent reads of the client.
func (reader *reader) WriteTo(destination io.Writer) (int64, error) {
	written, err := reader.file.WriteTo(destination)
	if err != nil && !errors.Is(err, io.EOF) {
		return written, translate(err, reader.path)
	}
	return written, err
}

func (reader *reader) Close() error {
	return reader.file.Close()
}

// OpenWrite creates a file, or continues one at an offset.
func (fileSystem *fileSystem) OpenWrite(_ context.Context, path string, offset int64, _ remote.WriteOptions) (remote.Writer, error) {
	fileSystem.log(remote.LogOut, "OPEN "+path+" for writing at "+itoa64(offset))
	flags := os.O_WRONLY | os.O_CREATE
	if offset == 0 {
		flags |= os.O_TRUNC
	}
	file, err := fileSystem.client.OpenFile(path, flags)
	if err != nil {
		return nil, translate(err, path)
	}
	if offset > 0 {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			file.Close()
			return nil, translate(err, path)
		}
	}
	return &writer{fileSystem: fileSystem, file: file, path: path}, nil
}

// MakeFolder creates a folder and its parents; an existing folder is fine.
func (fileSystem *fileSystem) MakeFolder(_ context.Context, path string) error {
	fileSystem.log(remote.LogOut, "MKDIR "+path)
	if err := fileSystem.client.MkdirAll(path); err != nil {
		return translate(err, path)
	}
	return nil
}

// Rename moves an entry, replacing a file at the destination, which the
// rename from a temporary name needs.
func (fileSystem *fileSystem) Rename(_ context.Context, from string, to string) error {
	fileSystem.log(remote.LogOut, "RENAME "+from+" "+to)
	if fileSystem.posixRename {
		return translate(fileSystem.client.PosixRename(from, to), from)
	}
	if information, err := fileSystem.client.Lstat(to); err == nil && !information.IsDir() {
		if err := fileSystem.client.Remove(to); err != nil {
			return translate(err, to)
		}
	}
	return translate(fileSystem.client.Rename(from, to), from)
}

// Remove deletes a file or an empty folder.
func (fileSystem *fileSystem) Remove(_ context.Context, path string) error {
	fileSystem.log(remote.LogOut, "REMOVE "+path)
	information, err := fileSystem.client.Lstat(path)
	if err != nil {
		return translate(err, path)
	}
	if information.IsDir() {
		return translate(fileSystem.client.RemoveDirectory(path), path)
	}
	return translate(fileSystem.client.Remove(path), path)
}

// SetModifiedTime sets the date of an entry.
func (fileSystem *fileSystem) SetModifiedTime(_ context.Context, path string, modified time.Time) error {
	return translate(fileSystem.client.Chtimes(path, modified, modified), path)
}

// SetPermissions changes the mode of an entry, of its content too when
// recursive.
func (fileSystem *fileSystem) SetPermissions(ctx context.Context, path string, mode uint32, recursive bool) error {
	fileSystem.log(remote.LogOut, "CHMOD "+formatMode(mode)+" "+path)
	if err := fileSystem.client.Chmod(path, os.FileMode(mode)); err != nil {
		return translate(err, path)
	}
	if !recursive {
		return nil
	}
	walker := fileSystem.client.Walk(path)
	for walker.Step() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := walker.Err(); err != nil {
			return translate(err, walker.Path())
		}
		if walker.Path() == path {
			continue
		}
		if walker.Stat().Mode()&os.ModeSymlink != 0 {
			continue
		}
		if err := fileSystem.client.Chmod(walker.Path(), os.FileMode(mode)); err != nil {
			return translate(err, walker.Path())
		}
	}
	return nil
}

// FreeSpace returns the space left for the user, through the statvfs
// extension of OpenSSH.
func (fileSystem *fileSystem) FreeSpace(_ context.Context, path string) (int64, error) {
	if !fileSystem.statVFS {
		return -1, failures.New(failures.KindNotSupported, "The server does not report its free space")
	}
	statistics, err := fileSystem.client.StatVFS(path)
	if err != nil {
		return -1, translate(err, path)
	}
	return int64(statistics.Bavail * statistics.Frsize), nil
}

// Ping sends a keep-alive request; an error means the connection dropped.
func (fileSystem *fileSystem) Ping(ctx context.Context) error {
	done := make(chan error, 1)
	go func() {
		_, _, err := fileSystem.sshClient.SendRequest(keepAliveRequest, true, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			return failures.Wrap(failures.KindConnectionLost, "The connection to the server dropped", err)
		}
		return nil
	case <-ctx.Done():
		return failures.Wrap(failures.KindConnectionLost, "The server stopped answering", ctx.Err())
	}
}

// AtomicWrites is false: the engine writes under a temporary name.
func (*fileSystem) AtomicWrites() bool { return false }

// Close ends the SFTP session and the SSH connections.
func (fileSystem *fileSystem) Close() error {
	fileSystem.log(remote.LogInfo, "Disconnected")
	err := fileSystem.client.Close()
	if closeError := fileSystem.sshClient.Close(); err == nil && closeError != nil && !errors.Is(closeError, net.ErrClosed) {
		err = closeError
	}
	if fileSystem.jumpClient != nil {
		fileSystem.jumpClient.Close()
	}
	if err != nil && isConnectionLost(err) {
		return nil
	}
	return err
}

func (fileSystem *fileSystem) log(direction string, text string) {
	if fileSystem.logger != nil {
		fileSystem.logger.Log(direction, text)
	}
}

// writer writes one remote file.
type writer struct {
	fileSystem *fileSystem
	file       *sftp.File
	path       string
}

func (writer *writer) Write(data []byte) (int, error) {
	count, err := writer.file.Write(data)
	if err != nil {
		return count, translate(err, writer.path)
	}
	return count, nil
}

// ReadFrom lets io.Copy use the concurrent writes of the client.
func (writer *writer) ReadFrom(source io.Reader) (int64, error) {
	count, err := writer.file.ReadFrom(source)
	if err != nil {
		return count, translate(err, writer.path)
	}
	return count, nil
}

// Commit closes the file and reports the size the server stored.
func (writer *writer) Commit(context.Context) (remote.Stored, error) {
	if err := writer.file.Close(); err != nil {
		return remote.Stored{}, translate(err, writer.path)
	}
	information, err := writer.fileSystem.client.Stat(writer.path)
	if err != nil {
		return remote.Stored{}, translate(err, writer.path)
	}
	return remote.Stored{Size: information.Size()}, nil
}

// Abort closes the file and removes it, unless it is kept for a resume.
func (writer *writer) Abort(_ context.Context, keep bool) error {
	writer.file.Close()
	if keep {
		return nil
	}
	if err := writer.fileSystem.client.Remove(writer.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return translate(err, writer.path)
	}
	return nil
}
