package s3

import (
	"testing"

	"shuttle/src/domain"
)

func pathsFileSystem(bucket string) *FileSystem {
	return &FileSystem{options: domain.S3Options{Bucket: bucket}}
}

func TestLocateWithoutBucket(t *testing.T) {
	fileSystem := pathsFileSystem("")
	cases := []struct {
		path        string
		bucket, key string
	}{
		{"/", "", ""},
		{"/photos", "photos", ""},
		{"/photos/", "photos", ""},
		{"/photos/2026/a.jpg", "photos", "2026/a.jpg"},
		{"/photos/odd/", "photos", "odd/"},
	}
	for _, current := range cases {
		got := fileSystem.locate(current.path)
		if got.bucket != current.bucket || got.key != current.key {
			t.Errorf("locate(%q) = %+v", current.path, got)
		}
	}
	if !fileSystem.isRoot("/") || fileSystem.isRoot("/photos") {
		t.Error("root detection")
	}
}

func TestLocateWithBucket(t *testing.T) {
	fileSystem := pathsFileSystem("data")
	cases := []struct{ path, key string }{
		{"/", ""},
		{"/2026/a.jpg", "2026/a.jpg"},
		{"/odd/", "odd/"},
	}
	for _, current := range cases {
		got := fileSystem.locate(current.path)
		if got.bucket != "data" || got.key != current.key {
			t.Errorf("locate(%q) = %+v", current.path, got)
		}
	}
	if fileSystem.isRoot("/") {
		t.Error("with a bucket the root is the top of the bucket, not the bucket list")
	}
}

func TestPathOfAndFolderPrefix(t *testing.T) {
	if got := pathsFileSystem("").pathOf("photos", "2026/a.jpg"); got != "/photos/2026/a.jpg" {
		t.Errorf("without bucket: %s", got)
	}
	if got := pathsFileSystem("").pathOf("photos", ""); got != "/photos" {
		t.Errorf("bucket path: %s", got)
	}
	if got := pathsFileSystem("data").pathOf("data", "odd/"); got != "/odd/" {
		t.Errorf("with bucket: %s", got)
	}
	for key, expected := range map[string]string{"": "", "/": "", "a": "a/", "a/": "a/", "a/b": "a/b/"} {
		if got := folderPrefix(key); got != expected {
			t.Errorf("folderPrefix(%q) = %q", key, got)
		}
	}
}

func TestCopySourceIsEscaped(t *testing.T) {
	got := copySource(location{bucket: "data", key: "with space/é+&.txt"})
	if got != "data/with%20space/%C3%A9+&.txt" {
		t.Errorf("copy source %s", got)
	}
}
