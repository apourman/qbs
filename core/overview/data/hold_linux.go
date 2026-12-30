package data

import (
	"errors"
	"os"
	"syscall"
)

// Hold locks a file beside the record. Linux lets go of it when qbs dies. Where it
// cannot be locked, as on some network drives, qbs goes on without.
func (r Records) Hold(folder string) (release func()) {
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return func() {}
	}
	// It stays when qbs ends: another start may be waiting for this very file.
	file, err := os.OpenFile(r.file(folder)+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}
	}
	for errors.Is(syscall.Flock(int(file.Fd()), syscall.LOCK_EX), syscall.EINTR) {
	}
	return func() { file.Close() }
}
