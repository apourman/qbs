package data

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// inUse is ERROR_SHARING_VIOLATION: another program has the file open.
const inUse = syscall.Errno(32)

// Hold waits for its turn at path until release is called: it keeps a file beside it open,
// which no other program may open meanwhile. Windows
// lets go of it when qbs dies. Where it cannot be opened, qbs goes on without.
func Hold(path string) (release func()) {
	for {
		release, busy := TryHold(path)
		if !busy {
			return release
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TryHold is Hold without waiting: busy says that another has its turn.
func TryHold(path string) (release func(), busy bool) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return func() {}, false
	}
	name, err := syscall.UTF16PtrFromString(path + ".lock")
	if err != nil {
		return func() {}, false
	}
	file, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return func() {}, errors.Is(err, inUse)
	}
	return func() { _ = syscall.CloseHandle(file) }, false
}
