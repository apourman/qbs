//go:build !linux && !windows

package data

import "os"

// No sandbox runs here, so there is no disk to copy.
func sparse(*os.File) error { return nil }

func written(_ *os.File, from, size int64) (start, end int64, err error) { return from, size, nil }
