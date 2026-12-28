package data_test

import (
	"net"
	"net/netip"
	"runtime"
	"testing"

	overviewfiles "github.com/apourman/qbs/qbs/overview/data"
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

func TestSameUserKnowsItsOwnConnection(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux says whose a connection is")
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
