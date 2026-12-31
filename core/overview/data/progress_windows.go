package data

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// Progress shows Windows's own progress box, that of copying files. It is used from one part
// of the program at a time.
type Progress struct{ dialog *progressDialog }

// progressDialog is Windows's IProgressDialog: a pointer to its table of functions.
type progressDialog struct{ functions *[15]uintptr }

// The places of those functions that are called, and its flags.
const (
	comRelease        = 2
	startDialog       = 3
	stopDialog        = 4
	setTitle          = 5
	setProgress       = 8
	setLine           = 10
	noMinimize        = 0x8
	marquee           = 0x20
	noTime            = 0x4
	noCancel          = 0x40
	apartmentThreaded = 0x2
	inProcess         = 0x1
)

var classProgressDialog = syscall.GUID{Data1: 0xF8383852, Data2: 0xFCD3, Data3: 0x11d1, Data4: [8]byte{0xA6, 0xB9, 0x00, 0x60, 0x97, 0xDF, 0x5B, 0xD4}}
var idProgressDialog = syscall.GUID{Data1: 0xEBBC7C04, Data2: 0x315E, Data3: 0x11d2, Data4: [8]byte{0xB6, 0x2F, 0x00, 0x60, 0x97, 0xDF, 0x5B, 0xD4}}

func (d *progressDialog) call(function int, args ...uintptr) {
	_, _, _ = syscall.SyscallN(d.functions[function], append([]uintptr{uintptr(unsafe.Pointer(d))}, args...)...)
}

func (d *progressDialog) title(text string) {
	if at, err := syscall.UTF16PtrFromString(text); err == nil {
		d.call(setTitle, uintptr(unsafe.Pointer(at)))
		runtime.KeepAlive(at)
	}
}

func (d *progressDialog) line(number uintptr, text string) {
	if at, err := syscall.UTF16PtrFromString(text); err == nil {
		d.call(setLine, number, uintptr(unsafe.Pointer(at)), 0, 0)
		runtime.KeepAlive(at)
	}
}

// Open implements domain.ProgressBoxes. Where Windows gives no such box, the work goes on
// without one.
func (p *Progress) Open(box overview.Progress) (close func()) {
	runtime.LockOSThread() // the box belongs to the thread that made it
	ole32 := syscall.NewLazyDLL("ole32.dll")
	initialized, _, _ := ole32.NewProc("CoInitializeEx").Call(0, apartmentThreaded)
	var dialog *progressDialog
	made, _, _ := ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&classProgressDialog)), 0, inProcess,
		uintptr(unsafe.Pointer(&idProgressDialog)), uintptr(unsafe.Pointer(&dialog)))
	if made == 0 && dialog != nil {
		dialog.title(box.Title)
		dialog.line(1, box.Says)
		flags := uintptr(noTime | noCancel | noMinimize)
		if box.Endless {
			flags |= marquee
		}
		dialog.call(startDialog, 0, 0, flags, 0)
		p.dialog = dialog
	}
	return func() {
		if p.dialog != nil {
			p.dialog.call(stopDialog)
			p.dialog.call(comRelease)
			p.dialog = nil
		}
		if int32(initialized) >= 0 {
			_, _, _ = ole32.NewProc("CoUninitialize").Call()
		}
		runtime.UnlockOSThread()
	}
}

func (p *Progress) reached(done, total int64) {
	if p.dialog == nil {
		return
	}
	const megabyte = 1 << 20
	says := fmt.Sprintf("Downloading: %.1f of %.1f MB", float64(done)/megabyte, float64(total)/megabyte)
	if done >= total {
		says = "Setting it up"
	}
	p.dialog.line(2, says)
	p.dialog.call(setProgress, uintptr(done), uintptr(total))
}
