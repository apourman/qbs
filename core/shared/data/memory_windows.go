package data

import (
	"fmt"
	"syscall"
	"unsafe"

	shared "github.com/apourman/qbs/core/shared/domain"
)

var globalMemoryStatus = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// MemoryHere asks Windows.
func MemoryHere() (shared.ComputerMemory, error) {
	var status struct {
		size, load    uint32
		total, free   uint64
		_, _, _, _, _ uint64
	}
	status.size = uint32(unsafe.Sizeof(status))
	if ok, _, err := globalMemoryStatus.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return shared.ComputerMemory{}, fmt.Errorf("ask Windows how much memory there is: %w", err)
	}
	return shared.ComputerMemory{TotalMB: int(status.total >> 20), FreeMB: int(status.free >> 20)}, nil
}
