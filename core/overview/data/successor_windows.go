package data

import (
	"net"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	shared "github.com/apourman/qbs/core/shared/data"
	domain "github.com/apourman/qbs/core/shared/domain"
)

// Start starts the new qbs, and only stays for whoever waits for this process, such as a
// terminal, which gets the status that the new one ends with. On Windows no program takes the
// place of another in its process. One that Windows takes for a virus makes room for the earlier one.
func (s Successor) Start(listeners []net.Listener) error {
	copies, err := copied(listeners)
	handles := make([]syscall.Handle, len(copies))
	for i, port := range copies {
		handles[i] = syscall.Handle(port)
	}
	if err == nil {
		next := exec.Cmd{
			Path: s.path, Args: os.Args, Env: handing(copies),
			Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
			// No other program that starts meanwhile gets them.
			SysProcAttr: &syscall.SysProcAttr{AdditionalInheritedHandles: handles},
		}
		if err = next.Start(); err == nil {
			for i, listener := range listeners {
				_ = syscall.CloseHandle(handles[i])
				_ = listener.Close()
			}
			_ = next.Wait()            // the status says what an error would
			_ = shared.PutBack(s.path) // where Windows took the new one for a virus while it ran
			os.Exit(next.ProcessState.ExitCode())
		}
		if shared.PutBack(s.path) {
			err = domain.TakenForVirus{Err: err}
		}
	}
	for _, handle := range handles {
		_ = syscall.CloseHandle(handle)
	}
	return err
}

func inherited(port uintptr) (uintptr, error) {
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, err
	}
	var handle syscall.Handle
	err = syscall.DuplicateHandle(self, syscall.Handle(port), self, &handle, 0, true, syscall.DUPLICATE_SAME_ACCESS)
	return uintptr(handle), err
}

// detach takes port from the completion port of the older qbs. Windows lets it have one alone,
// so this program could not wait for a connection otherwise.
func detach(port uintptr) {
	const replaceCompletion = 61 // FileReplaceCompletionInformation
	var none struct{ completionPort, key uintptr }
	var status struct{ status, information uintptr }
	// When it fails, taking the port does too.
	_, _, _ = syscall.NewLazyDLL("ntdll.dll").NewProc("NtSetInformationFile").Call(port, uintptr(unsafe.Pointer(&status)), uintptr(unsafe.Pointer(&none)), unsafe.Sizeof(none), replaceCompletion)
}
