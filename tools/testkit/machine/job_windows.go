package machine

import (
	"syscall"
	"unsafe"
)

// endWithMe has Windows end what this program starts when this program ends, since qbs may
// end a stand-in before its shell is done.
func endWithMe() {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	job, _, _ := kernel.NewProc("CreateJobObjectW").Call(0, 0)
	// A JOBOBJECT_EXTENDED_LIMIT_INFORMATION, of which only the flags are set.
	var limits struct {
		processTime, jobTime int64
		flags                uint32
		minimum, maximum     uintptr
		active               uint32
		affinity             uintptr
		priority, scheduling uint32
		io                   [6]uint64
		memory               [4]uintptr
	}
	const endOnClose, extendedLimits = 0x2000, 9
	limits.flags = endOnClose
	_, _, _ = kernel.NewProc("SetInformationJobObject").Call(job, extendedLimits, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	// The job stays open for as long as this program runs. -1 is this process.
	_, _, _ = kernel.NewProc("AssignProcessToJobObject").Call(job, ^uintptr(0))
}
