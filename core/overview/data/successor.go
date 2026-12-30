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

// Handed returns what NewSuccessor took.
func (s Successor) Handed() (listeners []net.Listener, restarted bool) {
	return s.listeners, s.restarted
}

// copied returns a copy of the port of each listener that stays open in the next program,
// unlike the port itself. The caller closes them, also after an error.
func copied(listeners []net.Listener) (copies []uintptr, err error) {
	for _, listener := range listeners {
		one, ok := listener.(syscall.Conn)
		if !ok {
			return copies, fmt.Errorf("%s cannot be handed over", listener.Addr())
		}
		raw, err := one.SyscallConn()
		if err != nil {
			return copies, err
		}
		var port uintptr
		if failed := raw.Control(func(fd uintptr) { port, err = inherited(fd) }); failed != nil {
			return copies, failed
		}
		if err != nil {
			return copies, err
		}
		copies = append(copies, port)
	}
	return copies, nil
}

// handing is the environment of the next program, which gets copies.
func handing(copies []uintptr) []string {
	numbers := make([]string, len(copies))
	for i, port := range copies {
		numbers[i] = strconv.FormatUint(uint64(port), 10)
	}
	return append(os.Environ(), handed+"="+strings.Join(numbers, ","))
}

// take takes the variable away, so that no program started from here takes itself for one.
func take() (listeners []net.Listener, restarted bool) {
	ports, restarted := os.LookupEnv(handed)
	if !restarted {
		return nil, false
	}
	_ = os.Unsetenv(handed)
	for _, one := range strings.Split(ports, ",") {
		port, err := strconv.ParseUint(one, 10, 31)
		if err != nil {
			continue
		}
		detach(uintptr(port))
		file := os.NewFile(uintptr(port), "port")
		listener, err := net.FileListener(file) // a copy, which no program started from here gets
		_ = file.Close()
		if tcp, ok := listener.(*net.TCPListener); ok && err == nil {
			listeners = append(listeners, tcp)
		}
	}
	return listeners, true
}
