package data

import (
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	overview "github.com/apourman/qbs/core/overview/domain"
)

// Connections looks connections up in what Linux keeps about them.
type Connections struct{}

// SameUser reports whether the program at the other end of conn, a connection within
// this computer, runs as this user. Root counts too: it can do anything here anyway,
// and in WSL it is how every program of Windows looks. Only Linux tells whose a
// connection is, so elsewhere everyone counts. In WSL's mirrored networking a program of
// Windows connects without any program here, so there one that nobody here can have made
// counts as well. Whoever counts still needs the page's pass.
func (Connections) SameUser(conn net.Conn) bool {
	if runtime.GOOS != "linux" {
		return true
	}
	client, ok := conn.RemoteAddr().(*net.TCPAddr)
	server, ok2 := conn.LocalAddr().(*net.TCPAddr)
	if !ok || !ok2 {
		return false
	}
	// A program may connect to 127.0.0.1 through an IPv6 socket, listed in tcp6.
	v4, _ := os.ReadFile("/proc/net/tcp")
	v6, _ := os.ReadFile("/proc/net/tcp6")
	lines, user := string(v4)+string(v6), os.Getuid()
	owner := Owner(lines, client.AddrPort(), server.AddrPort())
	return owner == 0 || owner == user ||
		FromWindows(lines, client.AddrPort(), server.AddrPort(), user) && mirrored()
}

// Networking asks WSL how it is connected.
type Networking struct{}

// Mode returns what wslinfo prints, which only WSL has.
func (Networking) Mode() (overview.NetworkingMode, error) {
	mode, err := said("wslinfo", "--networking-mode")
	return overview.NetworkingMode(mode), err
}

// mirrored reports whether WSL shares the network of Windows instead of passing its
// connections on.
// WSL's consomme mode, virtioproxy before WSL 2.9, is not mirrored: a container there
// can reach us through Windows unlisted.
func mirrored() bool {
	mode, err := Networking{}.Mode()
	return err == nil && mode == "mirrored"
}

// FromWindows reports whether, in mirrored networking, the lines of /proc/net/tcp and
// tcp6 leave only Windows as where the connection from client to server comes from: it
// is open at our end, and its other end is not listed, not even as closed. Mirrored
// networking also sends what programs here connect to through Windows, and nothing says
// that they keep their port on the way, so nobody but user and root may have a
// connection to the server's port at all. One that its program has let go of is listed
// as root's whoever made it, so of root's only an open or a finished one is let be.
func FromWindows(lines string, client, server netip.AddrPort, user int) bool {
	from, to := written(client), written(server)
	port := fmt.Sprintf(":%04X", server.Port())
	open := false
	for line := range strings.Lines(lines) {
		field := strings.Fields(line)
		if len(field) < 8 {
			continue
		}
		if slices.Contains(from, field[1]) && slices.Contains(to, field[2]) {
			return false
		}
		roots := field[7] == "0" && field[3] == "01"
		if strings.HasSuffix(field[2], port) && field[3] != "06" && field[7] != strconv.Itoa(user) && !roots {
			return false
		}
		if field[3] == "01" && slices.Contains(to, field[1]) && slices.Contains(from, field[2]) {
			open = true
		}
	}
	return open
}

// Owner finds the user whose program is connected from client to server in the lines
// of /proc/net/tcp and tcp6, or -1. A connection whose program has let go of it says
// nothing of its user any more, so only an open one counts.
func Owner(lines string, client, server netip.AddrPort) int {
	from, to := written(client), written(server)
	for line := range strings.Lines(lines) {
		// sl, local address, remote address, state, queues, timer, retransmits, user
		field := strings.Fields(line)
		if len(field) < 8 || field[3] != "01" || !slices.Contains(from, field[1]) || !slices.Contains(to, field[2]) {
			continue
		}
		if user, err := strconv.Atoi(field[7]); err == nil {
			return user
		}
	}
	return -1
}

// written returns the ways Linux writes at there: hexadecimal, each four bytes in
// this computer's order.
func written(at netip.AddrPort) []string {
	write := func(address []byte) string {
		var text strings.Builder
		for i := 0; i < len(address); i += 4 {
			fmt.Fprintf(&text, "%08X", binary.LittleEndian.Uint32(address[i:]))
		}
		return fmt.Sprintf("%s:%04X", text.String(), at.Port())
	}
	long := at.Addr().As16()
	if short := at.Addr().Unmap(); short.Is4() {
		four := short.As4()
		return []string{write(four[:]), write(long[:])}
	}
	return []string{write(long[:])}
}
