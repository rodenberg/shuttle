package remote

import (
	"path"
	"strings"
)

// Remote paths always use forward slashes, whatever the local system.

// Join joins remote path elements.
func Join(elements ...string) string {
	joined := path.Join(elements...)
	if joined == "." {
		return "/"
	}
	return joined
}

// Parent returns the folder holding a path; the parent of the root is the
// root.
func Parent(remotePath string) string {
	cleaned := Clean(remotePath)
	if cleaned == "/" {
		return "/"
	}
	parent := path.Dir(cleaned)
	if parent == "." {
		return "/"
	}
	return parent
}

// Base returns the last element of a path.
func Base(remotePath string) string {
	cleaned := Clean(remotePath)
	if cleaned == "/" {
		return ""
	}
	return path.Base(cleaned)
}

// Clean returns the shortest absolute form of a path, starting with a slash
// and without a trailing one.
func Clean(remotePath string) string {
	if remotePath == "" {
		return "/"
	}
	if !strings.HasPrefix(remotePath, "/") {
		remotePath = "/" + remotePath
	}
	return path.Clean(remotePath)
}

// Relative returns target relative to root, with forward slashes, or false
// when target is not inside root.
func Relative(root string, target string) (string, bool) {
	root = Clean(root)
	target = Clean(target)
	if root == target {
		return "", true
	}
	prefix := root
	if prefix != "/" {
		prefix += "/"
	}
	if !strings.HasPrefix(target, prefix) {
		return "", false
	}
	return strings.TrimPrefix(target, prefix), true
}

// KeepBothName returns the name "name (n).ext" for the n-th copy.
func KeepBothName(name string, copyNumber int) string {
	extension := path.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	if stem == "" {
		stem, extension = name, ""
	}
	return stem + " (" + itoa(copyNumber) + ")" + extension
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := []byte{}
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
