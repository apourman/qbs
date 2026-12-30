package data

import (
	"net"
	"os"
	"os/exec"
	"syscall"
)

// Start starts the new qbs, and only stays for whoever waits for this process, such as a
// terminal, which gets the status that the new one ends with. On Windows no program takes the
// place of another in its process.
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
			_ = next.Wait() // the status says what an error would
			os.Exit(next.ProcessState.ExitCode())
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
