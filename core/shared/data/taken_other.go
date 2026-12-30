//go:build !linux && !windows

package data

import "os"

// Taken returns the size of the file at path, which stands for the disk space it takes.
func Taken(path string) (int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}
