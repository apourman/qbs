package data_test

import (
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"testing"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
)

// Lines of /proc/net/tcp and tcp6: a client at 127.0.0.1:40000 of user 1001, one at
// 40001 whose program is gone, one of user 1002 through an IPv6 socket, and one at ::1.
const connections = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:10DE 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1 1 0
   1: 0100007F:9C40 0100007F:10DE 01 00000000:00000000 00:00000000 00000000  1001        0 2 1 0
   2: 0100007F:10DE 0100007F:9C40 01 00000000:00000000 00:00000000 00000000  1000        0 3 1 0
   3: 0100007F:9C41 0100007F:10DE 05 00000000:00000000 00:00000000 00000000     0        0 0 1 0
   4: 0000000000000000FFFF00000100007F:9C42 0000000000000000FFFF00000100007F:10DE 01 00000000:00000000 00:00000000 00000000  1002        0 4 1 0
   5: 00000000000000000000000001000000:9C43 00000000000000000000000001000000:10DE 01 00000000:00000000 00:00000000 00000000  1003        0 5 1 0
`

func TestOwnerIsTheUserAtTheOtherEnd(t *testing.T) {
	for client, want := range map[string]int{"127.0.0.1:40000": 1001, "127.0.0.1:40002": 1002, "[::1]:40003": 1003, "127.0.0.1:40001": -1, "127.0.0.1:40009": -1} {
		at := netip.MustParseAddrPort(client)
		server := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), 4318)
		if at.Addr().Is6() {
			server = netip.AddrPortFrom(netip.IPv6Loopback(), 4318)
		}
		if got := overviewfiles.Owner(connections, at, server); got != want {
			t.Errorf("%s belongs to %d, want %d", client, got, want)
		}
	}
}

// A line of /proc/net/tcp between two ports of 127.0.0.1.
func tcpLine(from, to int, state string, user int) string {
	return fmt.Sprintf("   0: 0100007F:%04X 0100007F:%04X %s 00000000:00000000 00:00000000 00000000 %5d        0 2 1 0\n", from, to, state, user)
}

func TestFromWindowsIsOneThatNoProgramHereCanHaveMade(t *testing.T) {
	const page, browser, us, other = 4318, 40000, 1000, 1001
	ours := tcpLine(page, browser, "01", us)
	for name, c := range map[string]struct {
		lines string
		want  bool
	}{
		"mirrored: the browser's end is in Windows":                    {ours, true},
		"mirrored: beside connections of ours, root's and closed ones": {ours + tcpLine(40001, page, "01", us) + tcpLine(40002, page, "01", 0) + tcpLine(40003, page, "06", 0), true},
		"mirrored: beside another user's connection elsewhere":         {ours + tcpLine(40001, 5432, "01", other), true},
		"nat: root passes it on":                                       {ours + tcpLine(browser, page, "01", 0), false},
		"another user's":                                               {ours + tcpLine(browser, page, "01", other), false},
		"another user closed theirs early":                             {ours + tcpLine(browser, page, "05", 0), false},
		"another user's, listed under another port":                    {ours + tcpLine(40001, page, "01", other), false},
		"another user's under another port, half closed":               {ours + tcpLine(40001, page, "05", other), false},
		"one let go of, under another port, listed as root's":          {ours + tcpLine(40001, page, "05", 0), false},
		"closed already: ours knows that the other left":               {tcpLine(page, browser, "08", us), false},
		"nothing to read":                                              {"", false},
	} {
		client, server := netip.MustParseAddrPort("127.0.0.1:40000"), netip.MustParseAddrPort("127.0.0.1:4318")
		if got := overviewfiles.FromWindows(c.lines, client, server, us); got != c.want {
			t.Errorf("%s: %t, want %t", name, got, c.want)
		}
	}
}

func TestSameUserKnowsItsOwnConnection(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Windows has no /proc/net, which says whose a connection is")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	own := overviewfiles.Connections{}
	if !own.SameUser(conn) {
		t.Error("a user's own connection is refused")
	}
	client.Close()
	if own.SameUser(conn) {
		t.Error("a connection whose program is gone is taken for the user's")
	}
}
