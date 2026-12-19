package s3

import (
	"strings"

	"shuttle/src/features/remote"
)

// folderSeparator ends the zero-byte objects that mark folders, and splits
// keys into folders.
const folderSeparator = "/"

// location is where a remote path points: the bucket list (no bucket), a
// bucket (no key), or an object or prefix in a bucket.
type location struct {
	bucket string
	key    string
}

// locate turns a remote path into a bucket and a key. With a bucket on the
// connection the path is the key itself, so the bucket never shows. A
// trailing slash is kept: a key may end with one.
func (fileSystem *FileSystem) locate(remotePath string) location {
	trimmed := strings.TrimLeft(remotePath, folderSeparator)
	if fileSystem.options.Bucket != "" {
		return location{bucket: fileSystem.options.Bucket, key: trimmed}
	}
	bucket, key, _ := strings.Cut(trimmed, folderSeparator)
	return location{bucket: bucket, key: key}
}

// pathOf returns the remote path of a key of a bucket.
func (fileSystem *FileSystem) pathOf(bucket string, key string) string {
	if fileSystem.options.Bucket != "" {
		return folderSeparator + key
	}
	if key == "" {
		return folderSeparator + bucket
	}
	return folderSeparator + bucket + folderSeparator + key
}

// folderPrefix returns the prefix listing a folder: the key with one
// trailing slash, or nothing for the top of a bucket.
func folderPrefix(key string) string {
	key = strings.TrimRight(key, folderSeparator)
	if key == "" {
		return ""
	}
	return key + folderSeparator
}

// isRoot tells whether the path is the bucket list.
func (fileSystem *FileSystem) isRoot(remotePath string) bool {
	return fileSystem.options.Bucket == "" && remote.Clean(remotePath) == folderSeparator
}
