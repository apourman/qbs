//go:build unix

package data

import (
	"io/fs"
	"syscall"
)

// fileID identifies a file whatever its name.
type fileID struct{ device, inode uint64 }

// usage returns the disk space a file takes, counting a file with several
// names once: Cargo hard-links much of its build output.
func usage(info fs.FileInfo, seen map[fileID]bool) int64 {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size()
	}
	if !info.IsDir() && stat.Nlink > 1 {
		id := fileID{uint64(stat.Dev), uint64(stat.Ino)}
		if seen[id] {
			return 0
		}
		seen[id] = true
	}
	return int64(stat.Blocks) * 512
}
