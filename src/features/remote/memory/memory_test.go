package memory

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/remotetest"
	"shuttle/src/shared/failures"
)

func TestConformance(t *testing.T) {
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		fileSystem := New()
		if err := fileSystem.MakeFolder(context.Background(), "/root"); err != nil {
			t.Fatal(err)
		}
		return fileSystem, "/root"
	}, remotetest.Options{})
}

func TestReadFaultDropsAfterTheGivenBytes(t *testing.T) {
	fileSystem := New()
	fileSystem.Put("/file", []byte("0123456789"), time.Now())
	fileSystem.SetFaults(Faults{FailReadAfter: 4})
	reader, err := fileSystem.OpenRead(context.Background(), "/file", 0)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(reader)
	if string(content) != "0123" || !failures.Is(err, failures.KindConnectionLost) {
		t.Fatalf("read %q with %v, expected 0123 and a connection loss", content, err)
	}
}

func TestWriteFaultKeepsWhatWasWritten(t *testing.T) {
	fileSystem := New()
	fileSystem.SetFaults(Faults{FailWriteAfter: 3})
	writer, err := fileSystem.OpenWrite(context.Background(), "/file", 0, remote.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	count, err := writer.Write([]byte("abcdef"))
	if count != 3 || err == nil {
		t.Fatalf("wrote %d with %v, expected 3 and an error", count, err)
	}
	if content, _ := fileSystem.Content("/file"); string(content) != "abc" {
		t.Fatalf("the partial file holds %q", content)
	}
}

func TestFaultTimesLimitsTheFaults(t *testing.T) {
	fileSystem := New()
	fileSystem.Put("/file", []byte("abc"), time.Now())
	fileSystem.SetFaults(Faults{FailReadAfter: 1, Times: 1})
	first, _ := fileSystem.OpenRead(context.Background(), "/file", 0)
	if _, err := io.ReadAll(first); err == nil {
		t.Fatal("the first read did not fail")
	}
	second, _ := fileSystem.OpenRead(context.Background(), "/file", 0)
	if content, err := io.ReadAll(second); err != nil || string(content) != "abc" {
		t.Fatalf("the second read gave %q, %v", content, err)
	}
}

func TestRefusedRenameAndWrongSize(t *testing.T) {
	fileSystem := New()
	fileSystem.Put("/a", []byte("x"), time.Now())
	fileSystem.SetFaults(Faults{RefuseRename: true, WrongSize: true})
	if err := fileSystem.Rename(context.Background(), "/a", "/b"); !failures.Is(err, failures.KindPermissionDenied) {
		t.Fatalf("rename gave %v", err)
	}
	writer, _ := fileSystem.OpenWrite(context.Background(), "/c", 0, remote.WriteOptions{})
	_, _ = writer.Write([]byte("xyz"))
	stored, err := writer.Commit(context.Background())
	if err != nil || stored.Size != 4 {
		t.Fatalf("commit reported %d, %v; expected the wrong size 4", stored.Size, err)
	}
}

func TestDialerFailure(t *testing.T) {
	fileSystem := New()
	broken := errors.New("refused")
	fileSystem.SetFaults(Faults{FailDial: broken})
	if _, err := fileSystem.Dialer().Dial(context.Background(), domainConnection(), remote.Environment{}); !errors.Is(err, broken) {
		t.Fatalf("dial gave %v", err)
	}
}

func domainConnection() domain.Connection { return domain.Connection{} }
