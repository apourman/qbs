// Package presentation serves the Overview page: every project's work and notes
// in one local web page.
package presentation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	overview "github.com/apourman/qbs/qbs/overview/domain"
	app "github.com/apourman/qbs/qbs/overview/usecases"
	web "github.com/apourman/qbs/qbs/shared/presentation"
)

// FindBacklog is the workspace feature's use case this command calls.
type FindBacklog interface {
	Execute(dir string) (root, items string, err error)
}

// The use cases this command calls.
type (
	// OpenPage opens the page in the browser.
	OpenPage interface{ Execute(url string) }
	// OpenWindow opens it in a window of its own.
	OpenWindow interface{ Execute(url string) }
	// HoldFolder makes the starts for one folder take turns.
	HoldFolder interface {
		Execute(folder string) (release func())
	}
	// FindApp looks for an app to use again instead of starting another.
	FindApp interface {
		Execute(folder string) (port string, ok bool)
	}
	// RecordApp records where an app listens, for FindApp.
	RecordApp interface {
		Execute(in app.RecordAppInput) error
	}
	// AddIcon adds an icon that starts the app.
	AddIcon interface {
		Execute(folder string) (where string, err error)
	}
	// ReadKey reads the key that keeps others on this computer out.
	ReadKey interface{ Execute() (overview.Key, error) }
	// CheckConnection reports whether a connection comes from this user.
	CheckConnection interface{ Execute(conn net.Conn) bool }
	// CheckWindowsBrowser reports whether every browser in Windows is refused, and in
	// which of WSL's networking modes.
	CheckWindowsBrowser interface {
		Execute() (mode overview.NetworkingMode, refused bool)
	}
	// ShowMessage puts a message on the screen of someone who has no terminal.
	ShowMessage interface{ Execute(message string) error }
)

// Commands runs qbs app.
type Commands struct {
	// FindBacklog finds the primary checkout of the project a directory is in.
	FindBacklog FindBacklog
	// Open wires the page to the projects in folder.
	Open func(folder string) Page
	// OpenPage opens the page in the browser, or is nil to only print its address.
	OpenPage OpenPage
	// OpenWindow opens it in a window of its own, for --window and an icon.
	OpenWindow OpenWindow
	// HoldFolder makes two starts for one folder take turns.
	HoldFolder HoldFolder
	// FindApp finds the app that a window can use again.
	FindApp FindApp
	// FindCurrentApp finds the one that a board can open in, and stops none.
	FindCurrentApp FindApp
	// RecordApp records where this one listens.
	RecordApp RecordApp
	// AddIcon adds the icon of --icon.
	AddIcon AddIcon
	// Address is where the page is served, unless something else uses it.
	Address string
	// ReadKey reads the key that keeps others on this computer out.
	ReadKey ReadKey
	// CheckConnection tells this user's programs from those of others.
	CheckConnection CheckConnection
	// CheckWindowsBrowser finds out why a window in Windows would stay empty.
	CheckWindowsBrowser CheckWindowsBrowser
	// ShowMessage tells that to whoever started the app from its icon.
	ShowMessage ShowMessage
}

// fromIcon is --window as an icon starts it, so with nobody at a terminal. Icons that
// older versions of qbs made still say --window.
const fromIcon = "--from-icon"

// windowsRefused says why no browser in Windows gets in under mode, and what to set.
func windowsRefused(mode overview.NetworkingMode) string {
	return fmt.Sprintf("Browsers in Windows cannot connect under WSL's %s networking: set networkingMode=mirrored in .wslconfig (Windows 11 22H2 or later), then restart WSL.", mode)
}

// iconWindow opens the window an icon asks for, and then says in a box why a window in
// Windows stays empty, if it does.
type iconWindow struct{ c Commands }

func (w iconWindow) Execute(url string) {
	w.c.OpenWindow.Execute(url)
	if mode, refused := w.c.CheckWindowsBrowser.Execute(); refused {
		_ = w.c.ShowMessage.Execute("If the window is empty, this is why. " + windowsRefused(mode)) // there is nowhere else to say it
	}
}

// Run runs qbs app args. Without a folder it shows the projects beside the one
// the directory cwd returns is in.
func (c Commands) Run(args []string, cwd func() (string, error), stdout io.Writer) error {
	option := ""
	if len(args) > 0 && strings.HasPrefix(args[0], "--") {
		if option, args = args[0], args[1:]; option != "--window" && option != "--icon" && option != fromIcon {
			return fmt.Errorf("app has no option %s, only --window and --icon", option)
		}
	}
	if len(args) > 1 {
		return errors.New("app accepts an optional folder of projects")
	}
	dir, err := cwd()
	if err != nil {
		return err
	}
	folder := dir
	if len(args) == 1 {
		if folder = args[0]; !filepath.IsAbs(folder) {
			folder = filepath.Join(dir, folder)
		}
	} else if root, _, err := c.FindBacklog.Execute(dir); err == nil {
		folder = filepath.Dir(root)
	}
	if info, err := os.Stat(folder); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", folder)
	}

	if option == "--icon" {
		where, err := c.AddIcon.Execute(folder)
		if err == nil {
			_, err = fmt.Fprintf(stdout, "Added qbs to %s. It opens the projects in %s.\n", where, web.Printable(folder))
		}
		return err
	}

	openPage, findApp := c.OpenPage, FindApp(nil)
	switch option {
	case "--window":
		openPage, findApp = c.OpenWindow, c.FindApp
	case fromIcon:
		openPage, findApp = iconWindow{c}, c.FindApp
	}
	return c.show(stdout, folder, "/", openPage, findApp, func(address string, reused bool) error {
		if reused {
			return nil // the window says enough
		}
		_, err := fmt.Fprintf(stdout, "All projects in %s: %s\nThis address works once, within %v. Press Ctrl+C to stop.\n", web.Printable(folder), address, overview.TicketLasts)
		return err
	})
}

// Board opens the board of the project at root, in the app that runs already for the
// folder around it or else in this one.
func (c Commands) Board(root string, stdout io.Writer) error {
	name := filepath.Base(root)
	return c.show(stdout, filepath.Dir(root), "/p/"+url.PathEscape(name)+"/", c.OpenPage, c.FindCurrentApp, func(address string, reused bool) error {
		ends := "Press Ctrl+C to stop."
		if reused {
			ends = "It stops when the qbs that is already running stops."
		}
		_, err := fmt.Fprintf(stdout, "Board of %s: %s\nThis address works once, within %d minutes. %s\n", web.Printable(name), address, int(overview.TicketLasts/time.Minute), ends)
		return err
	})
}

// show opens the page at path of the app for folder: one that findApp finds, or else this
// one, which it then serves until it is stopped. It first tells say an address that lets
// one browser in, and whether the app ran already, then on stdout why a browser in Windows
// would be refused. OpenPage and findApp may be nil.
func (c Commands) show(stdout io.Writer, folder, path string, openPage OpenPage, findApp FindApp, say func(address string, reused bool) error) error {
	started := time.Now()
	key, err := c.ReadKey.Execute()
	if err != nil {
		return fmt.Errorf("keep others on this computer out: %w", err)
	}
	// Each address lets one browser in.
	page := func(port string) string {
		return "http://" + net.JoinHostPort(host, port) + path + "?ticket=" + key.Ticket(port, time.Now())
	}
	port, listeners, err := c.place(folder, findApp)
	if err != nil {
		return err
	}
	if err := say(page(port), listeners == nil); err != nil {
		return err
	}
	if mode, refused := c.CheckWindowsBrowser.Execute(); refused {
		if _, err := fmt.Fprintln(stdout, windowsRefused(mode)); err != nil {
			return err
		}
	}
	if listeners == nil {
		if openPage != nil {
			openPage.Execute(page(port))
		}
		return nil
	}
	if openPage != nil {
		go openPage.Execute(page(port)) // it may take a while, and the page must answer meanwhile
	}
	for i, listener := range listeners {
		listeners[i] = ownListener{listener, c.CheckConnection}
	}
	return serve(listeners, Handler(c.Open(folder)), folder, started, newGuard(key, port, started))
}

// place returns the port of the app for folder: one that findApp finds, unless it is nil,
// or else this one, with what it listens on. Another start for folder waits
// meanwhile, so that two clicks at once end up with one app.
func (c Commands) place(folder string, findApp FindApp) (port string, listeners []net.Listener, err error) {
	// One folder can have several names.
	if folder, err = filepath.EvalSymlinks(folder); err != nil {
		return "", nil, err
	}
	defer c.HoldFolder.Execute(folder)()
	if findApp != nil {
		if port, ok := findApp.Execute(folder); ok {
			return port, nil, nil
		}
	}
	listeners, err = listen(c.Address)
	for try := 0; err != nil; try++ {
		if listeners, err = listen("127.0.0.1:0"); err != nil && try == 9 {
			return "", nil, err
		}
	}
	port = strconv.Itoa(listeners[0].Addr().(*net.TCPAddr).Port)
	// Without a record the page works as well; the icon may start another app later.
	_ = c.RecordApp.Execute(app.RecordAppInput{Folder: folder, Port: port})
	return port, listeners, nil
}

// listen takes the port of address, one of 127.0.0.1, there and at ::1. A browser takes
// a name under localhost for either, so another program at the second would be sent what
// lets a browser in.
func listen(address string) ([]net.Listener, error) {
	first, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, err
	}
	second, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(first.Addr().(*net.TCPAddr).Port)))
	switch {
	case err == nil:
		return []net.Listener{first, second}, nil
	case hasLoopback6():
		first.Close()
		return nil, err // another program holds it
	}
	return []net.Listener{first}, nil
}

// hasLoopback6 reports whether this computer has ::1 at all.
func hasLoopback6() bool {
	any, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		return false
	}
	any.Close()
	return true
}

// ownListener hangs up on every program of another user. Such a one may have seen the
// ticket in the command that opens a window, and be the first to use it.
type ownListener struct {
	net.Listener
	connections CheckConnection
}

func (l ownListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil || l.connections.Execute(conn) {
			return conn, err
		}
		conn.Close()
	}
}

// serve answers with page, behind guard, until it is told to stop, which a newer qbs
// does.
func serve(listeners []net.Listener, page http.Handler, folder string, started time.Time, guard *guard) error {
	stop := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.Handle("/", page)
	mux.HandleFunc("GET /api/app", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, map[string]any{"folder": folder, "started": started})
	})
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, map[string]any{})
		select {
		case stop <- struct{}{}:
		default: // it is stopping
		}
	})
	guard.next = mux
	server := http.Server{Handler: web.LocalOnly(guard)}
	done := make(chan error, 1)
	go func() {
		<-stop
		// It finishes what it was asked before, such as making a project.
		done <- server.Shutdown(context.Background())
	}()
	failed := make(chan error, len(listeners))
	for _, listener := range listeners {
		go func() { failed <- server.Serve(listener) }()
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-done
}
