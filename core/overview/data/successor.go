//go:build unix

package data

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// handed is the variable of contracts/restart.md, with the file descriptors of the open ports.
const handed = "QBS_RESTARTED"

// Successor is the program in this one's place.
type Successor struct {
	path      string
	listeners []net.Listener
	restarted bool
}

// NewSuccessor is called when qbs starts. Later Linux says something else of a file that was
// replaced, and a program started from here would get the ports that were handed over too.
func NewSuccessor() Successor {
	path, _ := os.Executable() // without it, the icon starts the new qbs
	listeners, restarted := take()
	return Successor{path, listeners, restarted}
}

// Start replaces this process, which keeps its number, and with it the terminal or the wsl.exe
// that it was started from.
func (s Successor) Start(listeners []net.Listener) error {
	// A program started meanwhile would keep the ports open too.
	syscall.ForkLock.Lock()
	defer syscall.ForkLock.Unlock()
	var fds []string
	for _, listener := range listeners {
		one, ok := listener.(syscall.Conn)
		if !ok {
			return fmt.Errorf("%s cannot be handed over", listener.Addr())
		}
		raw, err := one.SyscallConn()
		if err != nil {
			return err
		}
		var copied int
		// Unlike the port itself, a copy stays open in the next program.
		if failed := raw.Control(func(fd uintptr) { copied, err = syscall.Dup(int(fd)) }); failed != nil {
			return failed
		}
		if err != nil {
			return err
		}
		defer syscall.Close(copied)
		fds = append(fds, strconv.Itoa(copied))
	}
	return syscall.Exec(s.path, os.Args, append(os.Environ(), handed+"="+strings.Join(fds, ",")))
}

// Handed returns what NewSuccessor took.
func (s Successor) Handed() (listeners []net.Listener, restarted bool) {
	return s.listeners, s.restarted
}

// take takes the variable away, so that no program started from here takes itself for one.
func take() (listeners []net.Listener, restarted bool) {
	fds, restarted := os.LookupEnv(handed)
	if !restarted {
		return nil, false
	}
	_ = os.Unsetenv(handed)
	for _, one := range strings.Split(fds, ",") {
		fd, err := strconv.ParseUint(one, 10, 31)
		if err != nil {
			continue
		}
		file := os.NewFile(uintptr(fd), "port")
		listener, err := net.FileListener(file) // a copy, which no program started from here gets
		_ = file.Close()
		if tcp, ok := listener.(*net.TCPListener); ok && err == nil {
			listeners = append(listeners, tcp)
		}
	}
	return listeners, true
}
