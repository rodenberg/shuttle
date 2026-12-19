//go:build windows

package local

import "golang.org/x/sys/windows"

func freeSpace(path string) (int64, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return -1, err
	}
	var available, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(pointer, &available, &total, &free); err != nil {
		return -1, err
	}
	return int64(available), nil
}
