package data

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var finalPathName = syscall.NewLazyDLL("kernel32.dll").NewProc("GetFinalPathNameByHandleW")

// RealPath asks Windows, since filepath.EvalSymlinks does not follow a junction.
func RealPath(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	var name [32 << 10]uint16
	size, _, err := finalPathName.Call(file.Fd(), uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)), 0)
	if size == 0 || int(size) > len(name) {
		return "", fmt.Errorf("ask Windows where %s is: %w", path, err)
	}
	real := strings.TrimPrefix(syscall.UTF16ToString(name[:]), `\\?\`)
	if share, ok := strings.CutPrefix(real, `UNC\`); ok {
		real = `\\` + share
	}
	return real, nil
}
