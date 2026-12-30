package data

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// inUse is ERROR_SHARING_VIOLATION: another program has the file open.
const inUse = syscall.Errno(32)

// Hold keeps a file beside the record open, which no other program may open meanwhile. Windows
// lets go of it when qbs dies. Where it cannot be opened, qbs goes on without.
func (r Records) Hold(folder string) (release func()) {
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return func() {}
	}
	name, err := syscall.UTF16PtrFromString(r.file(folder) + ".lock")
	if err != nil {
		return func() {}
	}
	for {
		file, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return func() { _ = syscall.CloseHandle(file) }
		}
		if !errors.Is(err, inUse) {
			return func() {}
		}
		time.Sleep(20 * time.Millisecond)
	}
}
