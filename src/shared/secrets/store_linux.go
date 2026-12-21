//go:build !darwin && !windows

package secrets

// NewStore returns the store of files under the directory.
func NewStore(directory string) Store {
	return newFileStore(directory)
}
