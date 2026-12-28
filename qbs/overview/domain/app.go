package domain

import (
	"net"
	"time"
)

// Running is a qbs app that is serving its page.
type Running struct {
	// Folder holds the projects it shows.
	Folder  string
	Started time.Time
}

// Outdated reports whether qbs was built after r started, as after an update.
func (r Running) Outdated(built time.Time) bool { return built.After(r.Started) }

// Instance is the qbs app at the usual address, which another start may have left
// running.
type Instance interface {
	// Find returns it, or false when there is none.
	Find() (Running, bool)
	// Built returns when this program was built.
	Built() time.Time
	// Stop ends it once it is done with what it is doing. It fails when that
	// takes too long.
	Stop() error
}

// Connections tells whose the programs are that connect within this computer.
type Connections interface {
	// SameUser reports whether conn may be talked to as this user's own.
	SameUser(conn net.Conn) bool
}

// Desktop is what the user's computer shows beside the browser.
type Desktop interface {
	// Window shows url in a window of its own, without tabs or an address bar. It
	// returns once that is under way, so that qbs may end, or false when no program
	// here can.
	Window(url string) bool
	// AddIcon adds an icon called qbs that runs this program with args where the
	// user starts programs, and says where that is. It replaces an earlier one.
	AddIcon(args ...string) (where string, err error)
}
