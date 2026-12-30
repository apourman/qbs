//go:build !windows

package data

import "syscall"

// writable reports whether this user may put files in dir.
func writable(dir string) bool {
	const writeAndEnter = 0o3
	return syscall.Access(dir, writeAndEnter) == nil
}
