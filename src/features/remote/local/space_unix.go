//go:build !windows

package local

import "golang.org/x/sys/unix"

func freeSpace(path string) (int64, error) {
	var statistics unix.Statfs_t
	if err := unix.Statfs(path, &statistics); err != nil {
		return -1, err
	}
	return int64(statistics.Bavail) * int64(statistics.Bsize), nil
}
