package domain

import (
	"net"
	"time"
)

// Host is the name the page has in a browser, which takes any name under localhost
// for this computer. Cookies ignore ports, so under plain localhost every other page
// served on this computer would be sent the pass.
const Host = "qbs.localhost"

// Running is a qbs app that is serving its page.
type Running struct {
	// Folder holds the projects it shows.
	Folder  string
	Started time.Time
	// InTerminal says that it was started in a terminal, not from an icon or a window. Only
	// that qbs itself knows it.
	InTerminal bool
	// Updating says that it is updating qbs, or about to start the new one in its place.
	Updating bool
	// AtWork says who is at work in it, whom its end interrupts, or is "".
	AtWork string
}

// Outdated reports whether qbs was built after r started, as after an update.
func (r Running) Outdated(built time.Time) bool { return built.After(r.Started) }

// Current reports whether r serves folder and qbs was not built since it started.
func (r Running) Current(folder string, built time.Time) bool {
	return r.Folder == folder && !r.Outdated(built)
}

// Instances are this user's qbs apps that already run, each known by its port on this
// computer.
type Instances interface {
	// Find returns the one at port, or false when no qbs of this user is there. Its
	// folder has its links resolved.
	Find(port string) (Running, bool)
	// Built returns when this program was built.
	Built() time.Time
	// Stop ends the one at port once it is done with what it is doing. It fails when
	// that takes too long.
	Stop(port string) error
}

// Successor is the program that an update put in the place of this one.
type Successor interface {
	// Start has it go on with the ports of listeners, which stay open. Whoever started this
	// program sees no change: its process goes on, and ends when that one does. It returns only
	// when that fails, and this program can then go on.
	Start(listeners []net.Listener) error
	// Handed returns the listeners that such a start handed to this program, and whether there
	// was one.
	Handed() (listeners []net.Listener, restarted bool)
}

// Records keep where the app for each folder listens. A record may be out of date, so
// only what Instances finds there counts. Folders have their links resolved.
type Records interface {
	// Port returns the port recorded for folder, or false when there is none.
	Port(folder string) (string, bool)
	// Save records port for folder.
	Save(folder, port string) error
	// Hold keeps every other start for folder waiting until release is called.
	Hold(folder string) (release func())
}

// Listing names every port that is recorded, of all folders.
type Listing interface{ Ports() []string }

// Ports returns where an app for folder may listen: the recorded port, then usual.
func Ports(records Records, folder, usual string) []string {
	if recorded, ok := records.Port(folder); ok && recorded != usual {
		return []string{recorded, usual}
	}
	return []string{usual}
}

// Connections tells whose the programs are that connect within this computer.
type Connections interface {
	// SameUser reports whether conn may be talked to as this user's own.
	SameUser(conn net.Conn) bool
}

// Desktop is what the user's computer shows beside the browser.
type Desktop interface {
	// Window shows url in a window of a browser, without tabs or an address bar. It
	// returns once that is under way, so that qbs may end, or false when no program
	// here can.
	Window(url string) bool
	// OwnWindow shows the page of the app for folder in qbs's own window, which asks this
	// program for its address. It returns like Window, with false when that window is not
	// installed.
	OwnWindow(folder string) bool
	// OwnWindowRuns returns the processor, as Go names it, that qbs's own window has to be
	// built for, or false where there is no such window: anywhere but in WSL.
	OwnWindowRuns() (processor string, ok bool)
	// StartMenuIcon returns the qbs icon of the Windows Start menu, or false when there is
	// none, and anywhere but in WSL.
	StartMenuIcon() (Icon, bool, error)
	// AddIcon adds an icon called qbs that runs this program with args where the
	// user starts programs, and says where that is. It replaces an earlier one.
	AddIcon(args ...string) (where string, err error)
	// AddWindowIcon installs program, qbs's own window of release version, over an earlier
	// one, which may be open, keeps that version beside it for InstalledWindow, and adds the
	// icon like AddIcon, to show folder in that window.
	AddWindowIcon(program []byte, version, folder string) (where string, err error)
	// ReplaceWindow installs program like AddWindowIcon, and leaves the icon as it is. It
	// also fails when the version could not be kept, with an UnnotedWindow.
	ReplaceWindow(program []byte, version string) error
	// Tell shows message in a box of Windows, and returns once it is closed. It fails
	// where there is no Windows.
	Tell(message string) error
}

// UnnotedWindow is the error of ReplaceWindow where the window is in place, and only its
// version could not be kept.
type UnnotedWindow struct{ Why error }

func (u UnnotedWindow) Error() string { return u.Why.Error() }

// NetworkingMode is how WSL connects Linux to the network, such as nat, or "" outside
// WSL.
type NetworkingMode string

// RefusesWindows reports whether qbs app hangs up on every browser in Windows in this
// mode. WSL's consomme, virtioproxy before WSL 2.9, lets a container reach us through
// Windows looking just like such a browser.
func (m NetworkingMode) RefusesWindows() bool { return m == "consomme" || m == "virtioproxy" }

// Networking is how this computer is connected.
type Networking interface {
	// Mode returns WSL's networking mode. It fails where nothing says it, as outside WSL.
	Mode() (NetworkingMode, error)
}
