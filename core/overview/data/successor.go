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

// handed is the variable of contracts/restart.md, with the numbers of the open ports.
const handed = "QBS_RESTARTED"

// Successor is the program at Path. That is read when qbs starts, since Linux says something
// else of a file that was replaced.
type Successor struct{ Path string }

// Start replaces this process, which keeps its number, and with it the terminal or the wsl.exe
// that it was started from.
func (s Successor) Start(listeners []net.Listener) error {
	// A program started meanwhile would keep the ports open too.
	syscall.ForkLock.Lock()
	defer syscall.ForkLock.Unlock()
	var ports []string
	for _, listener := range listeners {
		one, ok := listener.(syscall.Conn)
		if !ok {
			return fmt.Errorf("%s cannot be handed over", listener.Addr())
		}
		raw, err := one.SyscallConn()
		if err != nil {
			return err
		}
		port := -1
		// Unlike the port itself, a copy stays open in the next program.
		if failed := raw.Control(func(fd uintptr) { port, err = syscall.Dup(int(fd)) }); failed != nil {
			return failed
		}
		if err != nil {
			return err
		}
		defer syscall.Close(port)
		ports = append(ports, strconv.Itoa(port))
	}
	return syscall.Exec(s.Path, os.Args, append(os.Environ(), handed+"="+strings.Join(ports, ",")))
}

// Handed takes the variable away, so that no program started from here takes itself for one.
func (Successor) Handed() (listeners []net.Listener, restarted bool) {
	ports, restarted := os.LookupEnv(handed)
	if !restarted {
		return nil, false
	}
	_ = os.Unsetenv(handed)
	for _, port := range strings.Split(ports, ",") {
		fd, err := strconv.ParseUint(port, 10, 31)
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
