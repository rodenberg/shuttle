// Package local puts the local disk behind the remote FileSystem interface,
// so uploads and downloads are copies between two file systems.
package local

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

const (
	folderMode = 0o755
	fileMode   = 0o644
)

// FileSystem is the local disk. Paths are native absolute paths.
type FileSystem struct{}

// New returns the local disk.
func New() *FileSystem {
	return &FileSystem{}
}

// Capabilities of the local disk.
func (*FileSystem) Capabilities() domain.Capabilities {
	return domain.Capabilities{Permissions: true, Rename: true, ServerSideCopy: true, Checksums: true, ResumeUploads: true, FreeSpace: true, SetModifiedTime: true}
}

// Info of the local disk.
func (*FileSystem) Info() remote.Info {
	home, _ := os.UserHomeDir()
	return remote.Info{Security: "Local", HomePath: home}
}

// List reads a folder in one page.
func (fileSystem *FileSystem) List(ctx context.Context, path string, _ string) (domain.Listing, error) {
	directoryEntries, err := os.ReadDir(path)
	if err != nil {
		return domain.Listing{}, Failure(err, path)
	}
	entries := make([]domain.Entry, 0, len(directoryEntries))
	for _, directoryEntry := range directoryEntries {
		if ctx.Err() != nil {
			return domain.Listing{}, ctx.Err()
		}
		entry, err := describe(filepath.Join(path, directoryEntry.Name()))
		if err != nil {
			continue
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(first, second int) bool { return entries[first].Name < entries[second].Name })
	free, err := fileSystem.FreeSpace(ctx, path)
	if err != nil {
		free = -1
	}
	return domain.Listing{Path: path, Entries: entries, FreeSpace: free}, nil
}

// Stat describes one file or folder.
func (*FileSystem) Stat(_ context.Context, path string) (domain.Entry, error) {
	entry, err := describe(path)
	if err != nil {
		return domain.Entry{}, Failure(err, path)
	}
	return entry, nil
}

func describe(path string) (domain.Entry, error) {
	information, err := os.Lstat(path)
	if err != nil {
		return domain.Entry{}, err
	}
	name := filepath.Base(path)
	entry := domain.Entry{
		Name:        name,
		Path:        path,
		Kind:        domain.EntryFile,
		Size:        information.Size(),
		ModifiedAt:  information.ModTime(),
		Permissions: information.Mode().String(),
		Hidden:      strings.HasPrefix(name, "."),
	}
	switch {
	case information.IsDir():
		entry.Kind = domain.EntryFolder
		entry.Size = 0
	case information.Mode()&os.ModeSymlink != 0:
		entry.Kind = domain.EntryLink
		entry.LinkTarget, _ = os.Readlink(path)
		if target, err := os.Stat(path); err == nil {
			entry.LinkToFolder = target.IsDir()
			if !target.IsDir() {
				entry.Size = target.Size()
			}
		}
	}
	return entry, nil
}

// OpenRead opens a file at an offset.
func (*FileSystem) OpenRead(_ context.Context, path string, offset int64) (io.ReadCloser, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, Failure(err, path)
	}
	if offset > 0 {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			file.Close()
			return nil, Failure(err, path)
		}
	}
	return file, nil
}

// OpenWrite creates or continues a file.
func (*FileSystem) OpenWrite(_ context.Context, path string, offset int64, _ remote.WriteOptions) (remote.Writer, error) {
	flags := os.O_WRONLY | os.O_CREATE
	if offset == 0 {
		flags |= os.O_TRUNC
	}
	file, err := os.OpenFile(path, flags, fileMode)
	if err != nil {
		return nil, Failure(err, path)
	}
	if offset > 0 {
		if err := file.Truncate(offset); err != nil {
			file.Close()
			return nil, Failure(err, path)
		}
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			file.Close()
			return nil, Failure(err, path)
		}
	}
	return &writer{file: file, path: path, written: offset}, nil
}

type writer struct {
	file    *os.File
	path    string
	written int64
}

func (writer *writer) Write(data []byte) (int, error) {
	count, err := writer.file.Write(data)
	writer.written += int64(count)
	if err != nil {
		return count, Failure(err, writer.path)
	}
	return count, nil
}

func (writer *writer) Commit(context.Context) (remote.Stored, error) {
	if err := writer.file.Sync(); err != nil {
		writer.file.Close()
		return remote.Stored{}, Failure(err, writer.path)
	}
	if err := writer.file.Close(); err != nil {
		return remote.Stored{}, Failure(err, writer.path)
	}
	information, err := os.Stat(writer.path)
	if err != nil {
		return remote.Stored{}, Failure(err, writer.path)
	}
	return remote.Stored{Size: information.Size()}, nil
}

func (writer *writer) Abort(_ context.Context, keep bool) error {
	writer.file.Close()
	if keep {
		return nil
	}
	if err := os.Remove(writer.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Failure(err, writer.path)
	}
	return nil
}

// MakeFolder creates a folder and its parents.
func (*FileSystem) MakeFolder(_ context.Context, path string) error {
	if err := os.MkdirAll(path, folderMode); err != nil {
		return Failure(err, path)
	}
	return nil
}

// Rename moves a file or folder, refusing to replace a folder.
func (*FileSystem) Rename(_ context.Context, from string, to string) error {
	if err := os.Rename(from, to); err != nil {
		return Failure(err, from)
	}
	return nil
}

// Remove deletes a file or an empty folder.
func (*FileSystem) Remove(_ context.Context, path string) error {
	if err := os.Remove(path); err != nil {
		return Failure(err, path)
	}
	return nil
}

// SetModifiedTime sets the modification time.
func (*FileSystem) SetModifiedTime(_ context.Context, path string, modified time.Time) error {
	if err := os.Chtimes(path, modified, modified); err != nil {
		return Failure(err, path)
	}
	return nil
}

// SetPermissions changes the mode, of the content too when recursive.
func (*FileSystem) SetPermissions(_ context.Context, path string, mode uint32, recursive bool) error {
	if !recursive {
		if err := os.Chmod(path, fs.FileMode(mode)); err != nil {
			return Failure(err, path)
		}
		return nil
	}
	return filepath.WalkDir(path, func(current string, _ fs.DirEntry, err error) error {
		if err != nil {
			return Failure(err, current)
		}
		if err := os.Chmod(current, fs.FileMode(mode)); err != nil {
			return Failure(err, current)
		}
		return nil
	})
}

// Copy duplicates a file on the disk.
func (fileSystem *FileSystem) Copy(ctx context.Context, from string, to string) error {
	information, err := os.Stat(from)
	if err != nil {
		return Failure(err, from)
	}
	if information.IsDir() {
		return failures.New(failures.KindNotSupported, "Folders are duplicated file by file")
	}
	source, err := os.Open(from)
	if err != nil {
		return Failure(err, from)
	}
	defer source.Close()
	destination, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, information.Mode().Perm())
	if err != nil {
		return Failure(err, to)
	}
	if _, err := io.Copy(destination, source); err != nil {
		destination.Close()
		os.Remove(to)
		return Failure(err, to)
	}
	if err := destination.Close(); err != nil {
		return Failure(err, to)
	}
	return fileSystem.SetModifiedTime(ctx, to, information.ModTime())
}

// FreeSpace returns the space left on the disk of the folder.
func (*FileSystem) FreeSpace(_ context.Context, path string) (int64, error) {
	return freeSpace(path)
}

// Close does nothing.
func (*FileSystem) Close() error { return nil }

// AtomicWrites is false: the engine writes under a temporary name.
func (*FileSystem) AtomicWrites() bool { return false }

// Failure turns an error of the operating system into a typed failure.
func Failure(err error, path string) error {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return failures.Wrap(failures.KindNotFound, fmt.Sprintf("%s does not exist", path), err)
	case errors.Is(err, os.ErrPermission):
		return failures.Wrap(failures.KindPermissionDenied, fmt.Sprintf("Permission denied for %s", path), err)
	case errors.Is(err, os.ErrExist):
		return failures.Wrap(failures.KindConflict, fmt.Sprintf("%s already exists", path), err)
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return failures.Wrap(failures.KindNoSpace, "The disk is full", err)
	case errors.Is(err, syscall.ENOTEMPTY):
		return failures.Wrap(failures.KindConflict, fmt.Sprintf("%s is not empty", path), err)
	}
	return err
}
