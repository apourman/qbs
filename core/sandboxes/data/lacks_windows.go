package data

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/apourman/qbs/core/sandboxes/domain"
)

// hypervisorPresent is WHvCapabilityCodeHypervisorPresent.
const hypervisorPresent = 0

// lacks asks Windows Hypervisor Platform whether it runs, as msb does. Windows only has its
// library, by its whole path, so that no other file with that name is loaded.
func lacks() domain.Lack {
	ask := syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "WinHvPlatform.dll")).NewProc("WHvGetCapability")
	if ask.Find() != nil {
		return domain.NoHypervisor
	}
	var present [16]uint32 // a WHV_CAPABILITY, which is larger than the one answer in it
	var written uint32
	result, _, _ := ask.Call(hypervisorPresent, uintptr(unsafe.Pointer(&present)), unsafe.Sizeof(present), uintptr(unsafe.Pointer(&written)))
	if int32(result) < 0 || present[0] == 0 {
		return domain.NoHypervisor
	}
	return ""
}

var compressedFileSize = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

// taken returns the disk space that the file at path takes, which for one with holes is less
// than its size.
func taken(path string) (int64, error) {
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
