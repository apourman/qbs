package data

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Hold waits for its turn at path, for which it locks a file beside it, until release is
// called. Linux lets go of it when qbs dies. Where it
// cannot be locked, as on some network drives, qbs goes on without.
func Hold(path string) (release func()) {
	release, _ = lock(path, syscall.LOCK_EX)
	return release
}

// TryHold is Hold without waiting: busy says that another has its turn.
func TryHold(path string) (release func(), busy bool) {
	return lock(path, syscall.LOCK_EX|syscall.LOCK_NB)
}

func lock(path string, how int) (release func(), busy bool) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return func() {}, false
	}
	// It stays when qbs ends: another start may be waiting for this very file.
	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, false
	}
	for {
		switch err := syscall.Flock(int(file.Fd()), how); {
		case errors.Is(err, syscall.EINTR):
		case errors.Is(err, syscall.EWOULDBLOCK):
			file.Close()
			return func() {}, true
		default:
			return func() { file.Close() }, false
		}
	}
}
