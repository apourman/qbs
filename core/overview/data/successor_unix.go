//go:build unix

package data

import (
	"net"
	"os"
	"syscall"
)

// Start replaces this process, which keeps its number, and with it the terminal or the wsl.exe
// that it was started from.
func (s Successor) Start(listeners []net.Listener) error {
	// A program started meanwhile would keep the ports open too.
	syscall.ForkLock.Lock()
	defer syscall.ForkLock.Unlock()
	copies, err := copied(listeners)
	for _, port := range copies {
		defer syscall.Close(int(port))
	}
	if err != nil {
		return err
	}
	return syscall.Exec(s.path, os.Args, handing(copies))
}

func inherited(fd uintptr) (uintptr, error) {
	port, err := syscall.Dup(int(fd))
	return uintptr(port), err
}

// detach is for Windows, where a port belongs to what waits for it in the older qbs.
func detach(uintptr) {}
