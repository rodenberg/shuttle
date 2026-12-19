package local

import (
	"os"
	"path/filepath"
	"testing"

	"shuttle/src/features/remote"
	"shuttle/src/features/remote/remotetest"
	"shuttle/src/shared/failures"
)

func TestConformance(t *testing.T) {
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		return New(), t.TempDir()
	}, remotetest.Options{Join: filepath.Join})
}

func TestFailureKinds(t *testing.T) {
	directory := t.TempDir()
	tests := []struct {
		name string
		err  error
		kind failures.Kind
	}{
		{"missing", func() error { _, err := os.Open(filepath.Join(directory, "missing")); return err }(), failures.KindNotFound},
		{"exists", func() error {
			path := filepath.Join(directory, "exists")
			_ = os.WriteFile(path, nil, 0o600)
			_, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL, 0o600)
			return err
		}(), failures.KindConflict},
		{"permission", os.ErrPermission, failures.KindPermissionDenied},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if kind := failures.KindOf(Failure(test.err, "file")); kind != test.kind {
				t.Fatalf("kind %q, expected %q", kind, test.kind)
			}
		})
	}
}

func TestFreeSpaceIsReported(t *testing.T) {
	listing, err := New().List(t.Context(), t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if listing.FreeSpace <= 0 {
		t.Fatalf("free space %d", listing.FreeSpace)
	}
}
