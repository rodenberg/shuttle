// Package remotetest is the conformance suite every FileSystem passes: list,
// stat, read and write at offsets, rename, remove, resume, large files and
// odd names.
package remotetest

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"sort"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// Factory opens the file system under test and returns an empty folder of
// it to work in.
type Factory func(t *testing.T) (fileSystem remote.FileSystem, root string)

// Options switch off checks a file system cannot pass.
type Options struct {
	// NoEmptyFolders: folders exist only while they hold something (S3
	// without folder markers).
	NoEmptyFolders bool
	// NoModifiedTime: the modification time cannot be set.
	NoModifiedTime bool
	// NoResume: writes cannot start at an offset.
	NoResume bool
	// LargeFileSize is the size of the large file test, 8 MiB by default.
	LargeFileSize int64
	// Join builds a path under the root; remote.Join by default. The local
	// disk passes filepath.Join.
	Join func(elements ...string) string
}

const (
	defaultLargeFileSize = 8 * 1024 * 1024
	operationTimeout     = 2 * time.Minute
	timeTolerance        = 2 * time.Second
)

// Run runs every check against the file system the factory opens.
func Run(t *testing.T, factory Factory, options Options) {
	t.Helper()
	if options.LargeFileSize == 0 {
		options.LargeFileSize = defaultLargeFileSize
	}
	if options.Join == nil {
		options.Join = remote.Join
	}
	checks := []struct {
		name  string
		check func(t *testing.T, fileSystem remote.FileSystem, root string, options Options)
	}{
		{"WriteThenReadBack", checkWriteThenRead},
		{"ReadAtOffset", checkReadAtOffset},
		{"WriteAtOffset", checkWriteAtOffset},
		{"ListAndStat", checkListAndStat},
		{"StatMissingIsNotFound", checkStatMissing},
		{"MakeFolderAndRemove", checkMakeFolder},
		{"Rename", checkRename},
		{"RenameReplacesAFile", checkRenameReplaces},
		{"Remove", checkRemove},
		{"SetModifiedTime", checkModifiedTime},
		{"AbortDropsTheFile", checkAbort},
		{"LargeFile", checkLargeFile},
		{"OddNames", checkOddNames},
		{"EmptyFile", checkEmptyFile},
	}
	for _, current := range checks {
		t.Run(current.name, func(t *testing.T) {
			fileSystem, root := factory(t)
			current.check(t, fileSystem, root, options)
		})
	}
}

func contextFor(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
	t.Cleanup(cancel)
	return ctx
}

// Write stores content at a path through OpenWrite and Commit.
func Write(t *testing.T, fileSystem remote.FileSystem, path string, content []byte) {
	t.Helper()
	ctx := contextFor(t)
	writer, err := fileSystem.OpenWrite(ctx, path, 0, remote.WriteOptions{Size: int64(len(content)), ModifiedAt: time.Now()})
	if err != nil {
		t.Fatalf("open %s for writing: %v", path, err)
	}
	if _, err := writer.Write(content); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	stored, err := writer.Commit(ctx)
	if err != nil {
		t.Fatalf("commit %s: %v", path, err)
	}
	if stored.Size != int64(len(content)) {
		t.Fatalf("commit %s reported %d bytes, wrote %d", path, stored.Size, len(content))
	}
}

// MakeFolder creates a folder, as the transfer engine does before writing
// into it.
func MakeFolder(t *testing.T, fileSystem remote.FileSystem, path string) {
	t.Helper()
	if err := fileSystem.MakeFolder(contextFor(t), path); err != nil {
		t.Fatalf("make folder %s: %v", path, err)
	}
}

// Read returns the content of a path from an offset.
func Read(t *testing.T, fileSystem remote.FileSystem, path string, offset int64) []byte {
	t.Helper()
	reader, err := fileSystem.OpenRead(contextFor(t), path, offset)
	if err != nil {
		t.Fatalf("open %s for reading: %v", path, err)
	}
	defer reader.Close()
	content, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return content
}

func names(entries []domain.Entry) []string {
	result := make([]string, 0, len(entries))
	for _, entry := range entries {
		result = append(result, entry.Name)
	}
	sort.Strings(result)
	return result
}

func checkWriteThenRead(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	path := options.Join(root, "hello.txt")
	Write(t, fileSystem, path, []byte("hello, shuttle"))
	if got := Read(t, fileSystem, path, 0); string(got) != "hello, shuttle" {
		t.Fatalf("read back %q", got)
	}
}

func checkReadAtOffset(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	path := options.Join(root, "offset.txt")
	Write(t, fileSystem, path, []byte("0123456789"))
	if got := Read(t, fileSystem, path, 4); string(got) != "456789" {
		t.Fatalf("read from 4 gave %q", got)
	}
}

func checkWriteAtOffset(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	if options.NoResume {
		t.Skip("this file system cannot write at an offset")
	}
	ctx := contextFor(t)
	path := options.Join(root, "resume.bin")
	Write(t, fileSystem, path, []byte("abcdef"))
	writer, err := fileSystem.OpenWrite(ctx, path, 3, remote.WriteOptions{Size: 8})
	if err != nil {
		t.Fatalf("open at offset: %v", err)
	}
	if _, err := writer.Write([]byte("XYZWV")); err != nil {
		t.Fatalf("write at offset: %v", err)
	}
	if _, err := writer.Commit(ctx); err != nil {
		t.Fatalf("commit at offset: %v", err)
	}
	if got := Read(t, fileSystem, path, 0); string(got) != "abcXYZWV" {
		t.Fatalf("after a write at offset 3 the file is %q", got)
	}
}

func checkListAndStat(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	ctx := contextFor(t)
	Write(t, fileSystem, options.Join(root, "a.txt"), []byte("aaa"))
	MakeFolder(t, fileSystem, options.Join(root, "folder"))
	Write(t, fileSystem, options.Join(root, "folder", "inside.txt"), []byte("b"))
	entries, err := remote.ListAll(ctx, fileSystem, root)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := names(entries); len(got) != 2 || got[0] != "a.txt" || got[1] != "folder" {
		t.Fatalf("listing has %v, expected [a.txt folder]", got)
	}
	for _, entry := range entries {
		switch entry.Name {
		case "a.txt":
			if entry.Kind != domain.EntryFile || entry.Size != 3 {
				t.Fatalf("a.txt listed as %+v", entry)
			}
		case "folder":
			if !entry.IsFolder() {
				t.Fatalf("folder listed as %+v", entry)
			}
		}
	}
	entry, err := fileSystem.Stat(ctx, options.Join(root, "a.txt"))
	if err != nil || entry.Size != 3 || entry.Kind != domain.EntryFile || entry.Name != "a.txt" {
		t.Fatalf("stat a.txt gave %+v, %v", entry, err)
	}
	folder, err := fileSystem.Stat(ctx, options.Join(root, "folder"))
	if err != nil || !folder.IsFolder() {
		t.Fatalf("stat folder gave %+v, %v", folder, err)
	}
}

func checkStatMissing(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	_, err := fileSystem.Stat(contextFor(t), options.Join(root, "missing.txt"))
	if !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("stat of a missing file gave %v, expected a notFound failure", err)
	}
}

func checkMakeFolder(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	ctx := contextFor(t)
	folder := options.Join(root, "made")
	if err := fileSystem.MakeFolder(ctx, folder); err != nil {
		t.Fatalf("make folder: %v", err)
	}
	if !options.NoEmptyFolders {
		entry, err := fileSystem.Stat(ctx, folder)
		if err != nil || !entry.IsFolder() {
			t.Fatalf("new folder stat gave %+v, %v", entry, err)
		}
	}
	if err := fileSystem.Remove(ctx, folder); err != nil {
		t.Fatalf("remove the empty folder: %v", err)
	}
	if _, err := fileSystem.Stat(ctx, folder); err == nil && !options.NoEmptyFolders {
		t.Fatal("the folder is still there after Remove")
	}
}

func checkRename(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	ctx := contextFor(t)
	from, to := options.Join(root, "before.txt"), options.Join(root, "after.txt")
	Write(t, fileSystem, from, []byte("moved"))
	if err := fileSystem.Rename(ctx, from, to); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, err := fileSystem.Stat(ctx, from); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("the old name still answers: %v", err)
	}
	if got := Read(t, fileSystem, to, 0); string(got) != "moved" {
		t.Fatalf("renamed file holds %q", got)
	}
}

func checkRenameReplaces(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	ctx := contextFor(t)
	partial, final := options.Join(root, "file.txt.filepart"), options.Join(root, "file.txt")
	Write(t, fileSystem, final, []byte("old"))
	Write(t, fileSystem, partial, []byte("new content"))
	if err := fileSystem.Rename(ctx, partial, final); err != nil {
		t.Fatalf("rename over an existing file: %v", err)
	}
	if got := Read(t, fileSystem, final, 0); string(got) != "new content" {
		t.Fatalf("the file holds %q after the rename", got)
	}
}

func checkRemove(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	ctx := contextFor(t)
	path := options.Join(root, "gone.txt")
	Write(t, fileSystem, path, []byte("x"))
	if err := fileSystem.Remove(ctx, path); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := fileSystem.Stat(ctx, path); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("stat after remove gave %v", err)
	}
	MakeFolder(t, fileSystem, options.Join(root, "tree"))
	MakeFolder(t, fileSystem, options.Join(root, "tree", "deep"))
	Write(t, fileSystem, options.Join(root, "tree", "deep", "leaf.txt"), []byte("x"))
	if err := remote.RemoveAll(ctx, fileSystem, options.Join(root, "tree"), true, nil); err != nil {
		t.Fatalf("remove a tree: %v", err)
	}
	if _, err := fileSystem.Stat(ctx, options.Join(root, "tree", "deep", "leaf.txt")); err == nil {
		t.Fatal("the tree is still there")
	}
}

func checkModifiedTime(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	if options.NoModifiedTime {
		t.Skip("this file system keeps no modification time")
	}
	ctx := contextFor(t)
	path := options.Join(root, "dated.txt")
	Write(t, fileSystem, path, []byte("x"))
	when := time.Date(2021, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := fileSystem.SetModifiedTime(ctx, path, when); err != nil {
		t.Fatalf("set the modification time: %v", err)
	}
	entry, err := fileSystem.Stat(ctx, path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if difference := entry.ModifiedAt.Sub(when); difference > timeTolerance || difference < -timeTolerance {
		t.Fatalf("modification time is %s, expected %s", entry.ModifiedAt, when)
	}
}

func checkAbort(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	ctx := contextFor(t)
	path := options.Join(root, "aborted.txt")
	writer, err := fileSystem.OpenWrite(ctx, path, 0, remote.WriteOptions{Size: 4})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := writer.Write([]byte("half")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := writer.Abort(ctx, false); err != nil {
		t.Fatalf("abort: %v", err)
	}
	if _, err := fileSystem.Stat(ctx, path); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("an aborted write left a file: %v", err)
	}
}

func checkLargeFile(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	content := make([]byte, options.LargeFileSize)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	path := options.Join(root, "large.bin")
	Write(t, fileSystem, path, content)
	if got := Read(t, fileSystem, path, 0); !bytes.Equal(got, content) {
		t.Fatalf("the large file came back with %d bytes, different from the %d sent", len(got), len(content))
	}
}

func checkOddNames(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	ctx := contextFor(t)
	odd := []string{"with space.txt", "accentué.txt", "日本語.txt", "semi;colon.txt", "plus+and&.txt", ".hidden"}
	for _, name := range odd {
		Write(t, fileSystem, options.Join(root, name), []byte(name))
	}
	entries, err := remote.ListAll(ctx, fileSystem, root)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	listed := map[string]bool{}
	for _, entry := range entries {
		listed[entry.Name] = true
		if entry.Name == ".hidden" && !entry.Hidden {
			t.Error(".hidden is not marked hidden")
		}
	}
	for _, name := range odd {
		if !listed[name] {
			t.Errorf("%q is missing from the listing %v", name, names(entries))
		}
		if got := Read(t, fileSystem, options.Join(root, name), 0); string(got) != name {
			t.Errorf("%q holds %q", name, got)
		}
	}
}

func checkEmptyFile(t *testing.T, fileSystem remote.FileSystem, root string, options Options) {
	path := options.Join(root, "empty.txt")
	Write(t, fileSystem, path, nil)
	entry, err := fileSystem.Stat(contextFor(t), path)
	if err != nil || entry.Size != 0 || entry.Kind != domain.EntryFile {
		t.Fatalf("empty file stat gave %+v, %v", entry, err)
	}
}
