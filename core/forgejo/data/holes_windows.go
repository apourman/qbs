package data

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// sparse has file take only the space that is written.
func sparse(file *os.File) error {
	const setSparse = 0x900c4
	var got uint32
	return syscall.DeviceIoControl(syscall.Handle(file.Fd()), setSparse, nil, 0, nil, 0, &got, nil)
}

// written returns the next part of file at or after from that was ever written, or size twice
// when nothing follows.
func written(file *os.File, from, size int64) (start, end int64, err error) {
	const queryAllocatedRanges, moreData = 0x940cf, syscall.Errno(234)
	type part struct{ offset, length int64 }
	in, out, got := part{from, size - from}, part{}, uint32(0)
	err = syscall.DeviceIoControl(syscall.Handle(file.Fd()), queryAllocatedRanges,
		(*byte)(unsafe.Pointer(&in)), uint32(unsafe.Sizeof(in)), (*byte)(unsafe.Pointer(&out)), uint32(unsafe.Sizeof(out)), &got, nil)
	if err != nil && !errors.Is(err, moreData) {
		return 0, 0, err
	}
	if got == 0 {
		return size, size, nil
	}
	return max(out.offset, from), min(out.offset+out.length, size), nil
}
