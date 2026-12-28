package data

import (
	"net"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// SameUser reports whether the program at the other end of conn, a connection within
// this computer, runs as this user. Root counts too: it can do anything here anyway,
// and in WSL it is how every program of Windows looks. Only Linux tells whose a
// connection is, so elsewhere everyone counts.
func SameUser(conn net.Conn) bool {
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
	owner := Owner(string(v4)+string(v6), client.AddrPort(), server.AddrPort())
	return owner == 0 || owner == os.Getuid()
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
	const digits = "0123456789ABCDEF"
	write := func(address []byte) string {
		var text strings.Builder
		for i := range address {
			b := address[i/4*4+3-i%4]
			text.WriteByte(digits[b>>4])
			text.WriteByte(digits[b&15])
		}
		port := strings.ToUpper(strconv.FormatUint(uint64(at.Port()), 16))
		return text.String() + ":" + strings.Repeat("0", 4-len(port)) + port
	}
	long := at.Addr().As16()
	if short := at.Addr().Unmap(); short.Is4() {
		four := short.As4()
		return []string{write(four[:]), write(long[:])}
	}
	return []string{write(long[:])}
}
