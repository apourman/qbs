package data

import (
	"syscall"
	"unsafe"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// Boxes shows boxes of Windows.
type Boxes struct{}

// The flags of MessageBoxW, and its answer for Yes.
const (
	mbYesNo         = 0x4
	mbIconQuestion  = 0x20
	mbIconNotice    = 0x40
	mbSecondDefault = 0x100
	mbForeground    = 0x10000
	mbTopmost       = 0x40000
	idYes           = 6
)

// Show implements domain.Boxes. It names Windows's own library, so that no other file of that
// name is loaded from beside the download.
func (Boxes) Show(box overview.Box) (bool, error) {
	says, err := syscall.UTF16PtrFromString(box.Says)
	if err != nil {
		return false, err
	}
	title, _ := syscall.UTF16PtrFromString("qbs")
	flags := uintptr(mbIconNotice)
	switch box.Kind {
	case overview.Question:
		flags = mbIconQuestion | mbYesNo
	case overview.CarefulQuestion:
		flags = mbIconQuestion | mbYesNo | mbSecondDefault
	}
	// Above Windows's own list of apps too, from which an uninstall is started.
	answer, _, err := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(says)), uintptr(unsafe.Pointer(title)), flags|mbForeground|mbTopmost)
	if answer == 0 {
		return false, err
	}
	return answer == idYes, nil
}
