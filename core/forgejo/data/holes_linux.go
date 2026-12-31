package data

import (
	"errors"
	"os"
	"syscall"
)

// sparse has file take only the space that is written. Here each file does.
func sparse(*os.File) error { return nil }

// written returns the next part of file at or after from that was ever written, or size twice
// when nothing follows.
func written(file *os.File, from, size int64) (start, end int64, err error) {
	const seekData, seekHole = 3, 4
	start, err = file.Seek(from, seekData)
	if errors.Is(err, syscall.ENXIO) {
		return size, size, nil
	}
	if err != nil {
		return 0, 0, err
	}
	end, err = file.Seek(start, seekHole)
	return start, end, err
}
