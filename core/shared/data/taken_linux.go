package data

import "syscall"

// Taken returns the disk space that the file at path takes.
func Taken(path string) (int64, error) {
	var stat syscall.Stat_t
	if err := syscall.Lstat(path, &stat); err != nil {
		return 0, err
	}
	return stat.Blocks * 512, nil
}
