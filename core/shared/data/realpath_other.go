//go:build !windows

package data

import "path/filepath"

// RealPath is path with every link in it followed.
func RealPath(path string) (string, error) { return filepath.EvalSymlinks(path) }
