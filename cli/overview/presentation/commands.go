// Package presentation runs qbs app and says where its page is. The page itself is in
// app/, which the composition root puts behind ServePage.
package presentation

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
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
	OpenWindow interface{ Execute(in app.OpenWindowInput) }
	// HoldFolder makes the starts for one folder take turns.
	HoldFolder interface {
		Execute(folder string) (release func())
	}
	// FindApp looks for an app to use again instead of starting another.
	FindApp interface {
		Execute(folder string) (port string, started time.Time, ok bool)
	}
	// TakePlace finds out whether this qbs took the place of an older one after an update, and
	// returns what that one listened on.
	TakePlace interface {
		Execute() (listeners []net.Listener, restarted bool)
	}
	// RecordApp records where an app listens, for FindApp.
	RecordApp interface {
		Execute(in app.RecordAppInput) error
	}
	// AddIcon adds an icon that starts the app.
	AddIcon interface {
		Execute(in app.AddIconInput) (app.AddIconOutput, error)
	}
	// InstallQbs installs qbs on Windows.
	InstallQbs interface {
		Execute(in app.InstallQbsInput) (app.InstalledQbs, error)
	}
	// UninstallQbs takes that installation away.
	UninstallQbs interface {
		Execute() (app.UninstalledQbs, error)
	}
	// ShowInstallation says where qbs is or goes on Windows.
	ShowInstallation interface {
		Execute(in app.ShowInstallationInput) (app.ShownInstallation, error)
	}
	// AddWebView installs what qbs's window needs, where Windows lacks it.
	AddWebView interface {
		Execute(in app.AddWebViewInput) (asks bool, err error)
	}
	// ShowBox puts a box of Windows on the screen.
	ShowBox interface {
		Execute(box overview.Box) (yes bool, err error)
	}
	// ShowProgress shows a box of Windows while qbs works.
	ShowProgress interface {
		Execute(progress overview.Progress) (done func())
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
	// ServePage answers as running, with the page of its folder, until it is told to stop. It
	// listens on listeners, all at port, and key signs the addresses that let a browser in.
	ServePage interface {
		Serve(listeners []net.Listener, port string, key overview.Key, running overview.Running) error
	}
)

// Commands runs qbs app.
type Commands struct {
	// FindBacklog finds the primary checkout of the project a directory is in.
	FindBacklog FindBacklog
	// ServePage serves the page.
	ServePage ServePage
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
	// TakePlace goes on in the place of an older one.
	TakePlace TakePlace
	// RecordApp records where this one listens.
	RecordApp RecordApp
	// AddIcon adds the icon of --icon, anywhere but on Windows.
	AddIcon AddIcon
	// InstallQbs does that on Windows, where the icon comes with an installation. It and
	// UninstallQbs are nil elsewhere.
	InstallQbs   InstallQbs
	UninstallQbs UninstallQbs
	// ShowInstallation, ShowBox, ShowProgress and SwitchOnSandboxes serve qbs setup and uninstall --ask,
	// on Windows. DefaultProjects is the folder of projects for one who has no icon yet.
	ShowInstallation  ShowInstallation
	ShowBox           ShowBox
	ShowProgress      ShowProgress
	SwitchOnSandboxes SwitchOnSandboxes
	AddWebView        AddWebView
	DefaultProjects   string
	// InstallForUser serves qbs setup on Linux, with ShowSandboxes. It is nil elsewhere, and
	// there UninstallQbs takes away what it installed. BySudo says that qbs runs under sudo.
	InstallForUser InstallForUser
	ShowSandboxes  ShowSandboxes
	BySudo         bool
	// Input is where the answer to a question of AddIcon or InstallQbs is read.
	Input io.Reader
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

// addressContract numbers the line of --address, which contracts/app-address.md
// describes. Other programs read it.
const addressContract = 1

// addressLine is that line.
type addressLine struct {
	Contract int       `json:"contract"`
	Address  string    `json:"address"`
	Started  time.Time `json:"started"`
	Problem  string    `json:"problem"`
}

// folderWindow opens the page of folder in a window, in qbs's own when that is installed.
type folderWindow struct {
	c      Commands
	folder string
}

func (w folderWindow) Execute(url string) {
	w.c.OpenWindow.Execute(app.OpenWindowInput{URL: url, Folder: w.folder})
}

// iconWindow opens the window an icon asks for, and then says in a box why a window in
// Windows stays empty, if it does. It is one of a browser: the icon starts qbs's own window
// without qbs, so one that starts qbs was made because that window could not be.
type iconWindow struct{ c Commands }

func (w iconWindow) Execute(url string) {
	w.c.OpenWindow.Execute(app.OpenWindowInput{URL: url})
	if mode, refused := w.c.CheckWindowsBrowser.Execute(); refused {
		_ = w.c.ShowMessage.Execute("If the window is empty, this is why. " + windowsRefused(mode)) // there is nowhere else to say it
	}
}

// Run runs qbs app args. Without a folder it shows the projects beside the one
// the directory cwd returns is in.
func (c Commands) Run(args []string, cwd func() (string, error), stdout io.Writer) error {
	option := ""
	if len(args) > 0 && strings.HasPrefix(args[0], "--") {
		if option, args = args[0], args[1:]; option != "--address" && option != "--window" && option != "--icon" && option != fromIcon {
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
	if info, err := os.Stat(folder); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("there is no folder %s", folder)
	} else if err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", folder)
	}

	if option == "--icon" && c.InstallQbs != nil {
		return c.install(folder, stdout)
	}
	if option == "--icon" {
		return c.addIcon(folder, stdout)
	}

	openPage, findApp := c.OpenPage, FindApp(nil)
	switch option {
	case "--address":
		return c.printAddress(stdout, folder)
	case "--window":
		openPage, findApp = folderWindow{c, folder}, c.FindApp
	case fromIcon:
		openPage, findApp = iconWindow{c}, c.FindApp
	}
	return c.show(stdout, folder, "/", option == "", openPage, findApp, func(address string, _ time.Time, _ string, reused bool) error {
		if reused {
			return nil // the window says enough
		}
		_, err := fmt.Fprintf(stdout, "All projects in %s: %s\nThis address works once, within %v. Press Ctrl+C to stop.\n", shared.Printable(folder), address, overview.TicketLasts)
		return err
	})
}

// addIcon adds an icon for the projects in folder. In WSL, where the icon there is opens a
// qbs on Windows, it asks first, and leaves it unless the answer is yes.
func (c Commands) addIcon(folder string, stdout io.Writer) error {
	in := app.AddIconInput{Folder: folder}
	added, err := c.AddIcon.Execute(in)
	if err == nil && added.Asks {
		if in.Icon, err = c.askWhichQbs(stdout, "on Windows", "in WSL"); err != nil {
			return err
		}
		added, err = c.AddIcon.Execute(in)
	}
	if err != nil {
		return err
	}
	var said []string
	if added.Kept {
		said = stillOpens("on Windows", folder, added.NoWindow)
	} else {
		said = append(said, fmt.Sprintf("Added qbs to %s. It opens the projects in %s.", added.Where, shared.Printable(folder)))
		if added.NoWindow != nil {
			said = append(said, fmt.Sprintf("It opens them in a browser window, because qbs's own window was not installed: %v.", added.NoWindow))
		}
		if added.Windows {
			said = append(said, "qbs on Windows still opens with: qbs app --window")
		}
	}
	_, err = fmt.Fprintln(stdout, strings.Join(said, "\n"))
	return err
}

// askWhichQbs asks whether the icon of the Start menu, which opens the qbs that has names,
// should open this one instead. Only yes does that: Enter, and no answer at all, is a no.
func (c Commands) askWhichQbs(stdout io.Writer, has, this string) (app.IconChoice, error) {
	if _, err := fmt.Fprintf(stdout, "The qbs icon in your Start menu opens qbs %s. Should it open this qbs %s instead? [y/N] ", has, this); err != nil {
		return app.AskWhichQbs, err
	}
	answer, _ := bufio.NewReader(c.Input).ReadString('\n') // no answer is a no
	if !strings.HasSuffix(answer, "\n") {
		fmt.Fprintln(stdout)
	}
	if word := strings.ToLower(strings.TrimSpace(answer)); word == "y" || word == "yes" {
		return app.IconOpensThisQbs, nil
	}
	return app.IconStays, nil
}

// stillOpens says that the icon stays with the qbs that has names, how this one opens, and,
// with noWindow, why it has no window of its own.
func stillOpens(has, folder string, noWindow error) []string {
	said := []string{fmt.Sprintf("The icon in your Start menu still opens qbs %s. This qbs opens with: qbs app --window \"%s\"", has, shared.Printable(folder))}
	if noWindow != nil {
		said = append(said, fmt.Sprintf("qbs's own window was not installed: %s.", strings.TrimSuffix(noWindow.Error(), ".")))
	}
	return said
}

// install installs qbs on Windows, with an icon for the projects in folder. Where the icon
// there is opens a qbs in WSL, it asks first, and leaves it unless the answer is yes.
func (c Commands) install(folder string, stdout io.Writer) error {
	in := app.InstallQbsInput{Projects: folder}
	done, err := c.InstallQbs.Execute(in)
	if err == nil && done.Asks {
		if in.Icon, err = c.askWhichQbs(stdout, "in "+shared.Printable(done.WSL), "on Windows"); err != nil {
			return err
		}
		done, err = c.InstallQbs.Execute(in)
	}
	if err != nil {
		return err
	}
	said := []string{fmt.Sprintf("Installed qbs in %s. In a new terminal, qbs runs it.", shared.Printable(done.Folder))}
	if done.Kept {
		said = append(said, stillOpens("in "+shared.Printable(done.WSL), folder, done.NoWindow)...)
	} else {
		said = append(said, fmt.Sprintf("Added qbs to the Windows Start menu. It opens the projects in %s.", shared.Printable(folder)))
		if done.NoWindow != nil {
			said = append(said, fmt.Sprintf("It opens them in a browser window, because qbs's own window was not installed: %s.", strings.TrimSuffix(done.NoWindow.Error(), ".")))
		}
		if done.WSL != "" {
			said = append(said, fmt.Sprintf("qbs in %s still opens with: qbs app --window", shared.Printable(done.WSL)))
		}
	}
	said = append(said, "To take this qbs away again, run: qbs uninstall")
	_, err = fmt.Fprintln(stdout, strings.Join(said, "\n"))
	return err
}

// Uninstall runs qbs uninstall args. With --ask it is what Windows's list of installed apps
// runs, so it asks and answers in boxes.
func (c Commands) Uninstall(args []string, stdout io.Writer) error {
	ask := len(args) == 1 && args[0] == "--ask"
	if len(args) > 0 && !ask {
		return errors.New("uninstall does not accept arguments")
	}
	if c.UninstallQbs == nil {
		return errors.New("uninstall takes away what qbs app --icon installs on Windows, and this is not Windows")
	}
	if ask && c.ShowBox == nil {
		return errors.New("uninstall --ask is for Windows's list of installed apps")
	}
	if ask {
		return c.boxed("qbs was not removed", func() error { return c.askAndUninstall(stdout) })
	}
	done, err := c.UninstallQbs.Execute()
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(stdout, tookAway(done))
	return err
}

func (c Commands) askAndUninstall(stdout io.Writer) error {
	shown, err := c.ShowInstallation.Execute(app.ShowInstallationInput{})
	if err != nil {
		return err
	}
	yes, err := c.ShowBox.Execute(overview.Box{Kind: overview.CarefulQuestion, Says: "Remove qbs from this computer?\n\n" + stays(cmp.Or(shown.Projects, c.usualProjects()), shown.Notes)})
	if err != nil || !yes {
		return err
	}
	closeProgress := c.ShowProgress.Execute(overview.Progress{Title: "Removing qbs", Says: "qbs is being removed.", Endless: true})
	done, err := c.UninstallQbs.Execute()
	closeProgress()
	if err != nil {
		return err
	}
	done.Projects = cmp.Or(done.Projects, c.usualProjects())
	_, err = c.ShowBox.Execute(overview.Box{Says: tookAway(done)})
	return err
}

// usualProjects is the folder that qbs setup made for projects, or "" when there is none. It
// is named where no icon says which folder was opened.
func (c Commands) usualProjects() string {
	if _, err := os.Stat(c.DefaultProjects); err != nil {
		return ""
	}
	return c.DefaultProjects
}

// boxed runs do, and says in a box why it failed, since its terminal closes with it.
func (c Commands) boxed(failed string, do func() error) error {
	err := do()
	if err != nil {
		_, _ = c.ShowBox.Execute(overview.Box{Says: failed + ": " + err.Error()})
	}
	return err
}

// tookAway says what an uninstall did, and where what it left is.
func tookAway(done app.UninstalledQbs) string {
	if !done.Installed {
		if done.Linux {
			return "qbs was not installed by its setup for your user, so there is nothing to take away.\n"
		}
		return "qbs is not installed for your Windows account, so there is nothing to take away.\n"
	}
	if done.Linux {
		return "Took qbs away: the program, its icon and its settings.\n" + stays(done.Projects, done.Notes) + "\n"
	}
	said := "Took qbs away: the program, its window, its settings and its PATH entry.\n"
	switch {
	case done.Icon:
		said = "Took qbs away: the program, its window, its settings, its PATH entry and its icon.\n"
	case done.WSL != "":
		said += fmt.Sprintf("The icon in your Start menu opens qbs in %s, so it stays.\n", shared.Printable(done.WSL))
	}
	return said + stays(done.Projects, done.Notes) + "\n"
}

// stays says where the user's projects and notes are, which an uninstall leaves.
func stays(projects, notes string) string {
	said := "Your projects and saved notes are where they were, and so is what qbs sync gave your agents."
	if projects != "" {
		said += "\nProjects: " + shared.Printable(projects)
	}
	if notes != "" {
		said += "\nNotes: " + shared.Printable(notes)
	}
	return said
}

// printAddress prints the line that gives another program a way into the app for folder,
// and opens nothing. It serves that app when none runs already.
func (c Commands) printAddress(stdout io.Writer, folder string) error {
	// The program that asked may go, and what qbs writes to it then must not end qbs.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	// The problem is in the line, so show has nothing else to print.
	return c.show(io.Discard, folder, "/", false, nil, c.FindApp, func(address string, started time.Time, problem string, _ bool) error {
		err := json.NewEncoder(stdout).Encode(addressLine{addressContract, address, started.UTC(), problem})
		if left(err) {
			return nil // before the line came, and qbs goes on all the same
		}
		return err
	})
}

// left reports whether err says that whoever qbs writes to has gone. Windows has two errors of
// its own for that, ERROR_BROKEN_PIPE and ERROR_NO_DATA.
func left(err error) bool {
	var code syscall.Errno
	return errors.As(err, &code) && (code == syscall.EPIPE || runtime.GOOS == "windows" && (code == 109 || code == 232))
}

// Board opens the board of the project at root, in the app that runs already for the
// folder around it or else in this one.
func (c Commands) Board(root string, stdout io.Writer) error {
	name := filepath.Base(root)
	return c.show(stdout, filepath.Dir(root), "/p/"+url.PathEscape(name)+"/", true, c.OpenPage, c.FindCurrentApp, func(address string, _ time.Time, _ string, reused bool) error {
		ends := "Press Ctrl+C to stop."
		if reused {
			ends = "It stops when the qbs that is already running stops."
		}
		_, err := fmt.Fprintf(stdout, "Board of %s: %s\nThis address works once, within %d minutes. %s\n", shared.Printable(name), address, int(overview.TicketLasts/time.Minute), ends)
		return err
	})
}

// show opens the page at path of the app for folder: one that findApp finds, or else this
// one, which it then serves until it is stopped. It first tells say an address that lets
// one browser in, when that app started, why a browser in Windows would be refused, or
// "", and whether the app ran already. Then it writes that reason on stdout. InTerminal says
// that a person at a terminal asked for it. OpenPage and findApp may be nil. One that took the
// place of an older qbs says and opens nothing: whoever started that one has the page already.
func (c Commands) show(stdout io.Writer, folder, path string, inTerminal bool, openPage OpenPage, findApp FindApp, say func(address string, started time.Time, problem string, reused bool) error) error {
	key, err := c.ReadKey.Execute()
	if err != nil {
		return fmt.Errorf("keep others on this computer out: %w", err)
	}
	// Each address lets one browser in.
	page := func(port string) string {
		return "http://" + net.JoinHostPort(overview.Host, port) + path + "?ticket=" + key.Ticket(port, time.Now())
	}
	handed, restarted := c.TakePlace.Execute()
	if restarted {
		stdout, openPage, say = io.Discard, nil, func(string, time.Time, string, bool) error { return nil }
	}
	port, started, listeners, err := c.place(folder, handed, findApp)
	if err != nil {
		return err
	}
	reused := listeners == nil
	problem := ""
	if mode, refused := c.CheckWindowsBrowser.Execute(); refused {
		problem = windowsRefused(mode)
	}
	if err := say(page(port), started, problem, reused); err != nil {
		return err
	}
	if problem != "" {
		if _, err := fmt.Fprintln(stdout, problem); err != nil {
			return err
		}
	}
	if reused {
		if openPage != nil {
			openPage.Execute(page(port))
		}
		return nil
	}
	if openPage != nil {
		go openPage.Execute(page(port)) // it may take a while, and the page must answer meanwhile
	}
	for i, listener := range listeners {
		listeners[i] = ownListener{listener.(*net.TCPListener), c.CheckConnection}
	}
	return c.ServePage.Serve(listeners, port, key, overview.Running{Folder: folder, Started: started, InTerminal: inTerminal})
}

// place returns the port of the app for folder: one that findApp finds, unless it is nil,
// with when it started, or else this one, with what it listens on. Another start for
// folder waits meanwhile, so that two clicks at once end up with one app. With the listeners that
// an older qbs handed over it asks for none, since it would be asking itself.
func (c Commands) place(folder string, handed []net.Listener, findApp FindApp) (port string, started time.Time, listeners []net.Listener, err error) {
	if len(handed) > 0 {
		return portOf(handed), time.Now(), handed, nil
	}
	// One folder can have several names.
	if folder, err = filepath.EvalSymlinks(folder); err != nil {
		return "", started, nil, err
	}
	defer c.HoldFolder.Execute(folder)()
	if findApp != nil {
		if port, started, ok := findApp.Execute(folder); ok {
			return port, started, nil, nil
		}
	}
	listeners, err = listen(c.Address)
	for try := 0; err != nil; try++ {
		if listeners, err = listen("127.0.0.1:0"); err != nil && try == 9 {
			return "", started, nil, err
		}
	}
	port = portOf(listeners)
	// Without a record the page works as well; the icon may start another app later.
	_ = c.RecordApp.Execute(app.RecordAppInput{Folder: folder, Port: port})
	return port, time.Now(), listeners, nil
}

func portOf(listeners []net.Listener) string {
	return strconv.Itoa(listeners[0].Addr().(*net.TCPAddr).Port)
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
	*net.TCPListener
	connections CheckConnection
}

func (l ownListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.TCPListener.Accept()
		if err != nil || l.connections.Execute(conn) {
			return conn, err
		}
		conn.Close()
	}
}
