package data

import (
	"syscall"
	"unsafe"
)

var compressedFileSize = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

// Taken returns the disk space that the file at path takes, which for one with holes is less
// than its size.
func Taken(path string) (int64, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var high uint32
	low, _, err := compressedFileSize.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xffffffff && err != syscall.Errno(0) {
		return 0, err
	}
	return int64(high)<<32 | int64(uint32(low)), nil
}
