package qbs_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overviewdomain "github.com/apourman/qbs/core/overview/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// atUsualAddress is a qbs whose usual address is free for it to take, and that
// address: a port chosen now, and held until the program is built.
func atUsualAddress(t *testing.T) (bin func() (string, error), address string) {
	t.Helper()
	free, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = free.Close() })
	address = free.Addr().String()
	return sync.OnceValues(func() (string, error) {
		defer free.Close()
		return build(version, usual.url, address)
	}), address
}

// updated makes the program bin built look built since, as an update does.
func updated(t *testing.T, bin func() (string, error)) {
	t.Helper()
	path, err := bin()
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Skip("cannot change when the program was built: ", err)
	}
}

// inBackground starts qbs args, built by bin. It returns where its end arrives, and how
// to kill one that a test left running.
func inBackground(t *testing.T, bin func() (string, error), args ...string) (ended <-chan error, kill func()) {
	t.Helper()
	path, err := bin()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, args...)
	var said bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = environment(), io.Discard, &said, time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		if err != nil {
			err = fmt.Errorf("%w: %s", err, said.String())
		}
		done <- err
	}()
	return done, func() { _ = cmd.Process.Kill() }
}

// icon is the qbs icon of a computer where another program holds the usual address.
type icon struct {
	t       *testing.T
	address string
	opened  string // what the browser was started with
	ended   chan error
	running int
	kills   []func()
}

func newIcon(t *testing.T) *icon {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no google-chrome on PATH: qbs looks for Chrome in Program Files there, so no stand-in is started")
	}
	bin := t.TempDir()
	machine.Home(t, t.TempDir())
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	i := &icon{t: t, address: taken, opened: machine.Program(t, bin, "google-chrome", "", ""), ended: make(chan error, 10)}
	t.Cleanup(func() {
		for port := range i.ports() {
			if err := (overviewfiles.Instances{Key: overviewfiles.UserKey{}.Key}).Stop(port); err != nil {
				t.Error(err)
			}
		}
		for ; i.running > 0; i.running-- {
			i.end()
		}
		for _, kill := range i.kills {
			kill()
		}
	})
	return i
}

// click runs what the icon runs.
func (i *icon) click(folder string) {
	i.running++
	done, kill := inBackground(i.t, program, "app", "--window", folder)
	i.kills = append(i.kills, kill)
	go func() { i.ended <- <-done }()
}

// end waits for one of the clicks to end.
func (i *icon) end() {
	i.t.Helper()
	select {
	case err := <-i.ended:
		if err != nil {
			i.t.Error(err)
		}
	case <-time.After(10 * time.Second):
		i.t.Error("a qbs is still running")
	}
}

// ports returns how many windows each port was opened in.
func (i *icon) ports() map[string]int {
	text, _ := os.ReadFile(i.opened)
	ports := map[string]int{}
	for _, at := range regexp.MustCompile(`qbs\.localhost:(\d+)/\?ticket=`).FindAllStringSubmatch(string(text), -1) {
		ports[at[1]]++
	}
	return ports
}

// shows waits until n windows are open, and wants them on servers apps.
func (i *icon) shows(windows, servers int) {
	i.t.Helper()
	machine.Eventually(i.t, i.opened, windows)
	for ; i.running > servers; i.running-- {
		i.end()
	}
	if got := i.ports(); len(got) != servers {
		i.t.Errorf("windows on %v, want %d server", got, servers)
	}
}

func TestAppLetsInOnlyTheBrowserItOpened(t *testing.T) {
	folder := machine.Projects(t, map[string]string{
		"one/.backlog/items/001-a.md":        "---\ntitle: Secret plan\nstatus: open\n---\n",
		"one/.artifacts/ui/mock.html":        "<title>Mock</title><img src=pic.png>",
		"one/.artifacts/ui/pic.png":          "a picture",
		"one/.specs/x/spec.md":               "# Spec",
		"two/.artifacts/ui/mock.html":        "<title>Other</title>",
		"one/.artifacts/ui/with space/x.txt": "text",
	})
	home := t.TempDir()
	machine.Home(t, home)
	// Its usual address is free, so that it can start again at the same one.
	bin, address := atUsualAddress(t)
	app := startServing(t, bin, folder)
	if app.Address != address {
		t.Fatalf("it took %s, want %s", app.Address, address)
	}

	stranger := app.Browser()
	for _, path := range []string{"/", "/api/overview", "/api/setup", "/api/versions", "/api/app", "/p/one/", "/p/one/api/items", "/files/one/artifacts/ui/mock.html", "/ui.css", "/?ticket=made.up.one"} {
		if status, body, _ := app.Get(stranger, path); status != http.StatusForbidden || strings.Contains(body, "Secret") || strings.Contains(body, folder) {
			t.Errorf("a stranger got %s: %d %.200s", path, status, body)
		}
	}
	for _, path := range []string{"/api/projects", "/api/stop", "/p/one/api/items"} {
		res, err := stranger.Post("http://qbs.localhost"+path, "application/json", strings.NewReader(`{"name":"x","about":"y","title":"z"}`))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("a stranger could POST %s: %d", path, res.StatusCode)
		}
	}
	if _, body, _ := app.Get(stranger, "/"); !strings.Contains(body, "qbs app") || !strings.Contains(body, "<html") {
		t.Errorf("a stranger is not told how to open qbs: %s", body)
	}

	mine := app.Browser()
	status, body, at := app.Get(mine, app.Opened)
	if status != http.StatusOK || !strings.Contains(body, "<title>qbs</title>") || strings.Contains(at, "ticket") {
		t.Fatalf("opened %s: %d at %s", app.Opened, status, at)
	}
	for _, path := range []string{"/api/overview", "/p/one/", "/ui.css", "/files/one/artifacts/ui/pic.png"} {
		if status, body, _ := app.Get(mine, path); status != http.StatusOK {
			t.Errorf("%s = %d %s", path, status, body)
		}
	}
	if status, _, _ := app.Get(app.Browser(), app.Opened); status != http.StatusForbidden {
		t.Errorf("the same ticket let in a second browser: %d", status)
	}
	if status, _, at := app.Get(mine, app.Opened); status != http.StatusOK || strings.Contains(at, "ticket") {
		t.Errorf("reloading the opened address: %d at %s", status, at)
	}
	// An address typed by hand leads to the name that has the pass.
	_, port, _ := net.SplitHostPort(app.Address)
	if status, _, at := app.Get(mine, "http://localhost:"+port+"/?project=one"); status != http.StatusOK || at != "http://qbs.localhost:"+port+"/?project=one" {
		t.Errorf("localhost led to %d at %s", status, at)
	}

	// An artifact page has an origin of its own, so its pictures come without the
	// pass. Its address lets them in, and nothing of another project.
	_, body, at = app.Get(mine, "/files/one/artifacts/ui/mock.html")
	if !strings.Contains(body, "Mock") || !strings.HasSuffix(at, "/one/artifacts/ui/mock.html") {
		t.Fatalf("the artifact page: %s at %s", body, at)
	}
	base := strings.TrimSuffix(at, "one/artifacts/ui/mock.html")
	for path, want := range map[string]int{
		base + "one/artifacts/ui/pic.png": 200, base + "one/artifacts/ui/with%20space/x.txt": 200, base + "two/artifacts/ui/mock.html": 403,
		base + "one/../two/artifacts/ui/mock.html": 403, base + "one/..%2Ftwo/artifacts/ui/mock.html": 403, strings.Replace(base, "/open/", "/open/x", 1) + "one/artifacts/ui/pic.png": 403,
	} {
		if status, body, _ := app.Get(stranger, path); status != want || strings.Contains(body, "Other") {
			t.Errorf("a picture without the pass: %s = %d, want %d", path, status, want)
		}
	}

	// What Claude remembers is not a page's to show, and a link from an artifact to
	// another folder needs the pass.
	for path, want := range map[string]int{base + "one/memory/x.md": 403, base + "one/specs/x/spec.md": 403} {
		if status, _, _ := app.Get(stranger, path); status != want {
			t.Errorf("%s without the pass = %d, want %d", path, status, want)
		}
	}
	if status, body, _ := app.Get(mine, base+"one/specs/x/spec.md"); status != http.StatusOK || !strings.Contains(body, "Spec") {
		t.Errorf("a link from an artifact to a spec = %d %s", status, body)
	}

	// The key is only the user's to read, and is never shown.
	path := filepath.Join(home, ".config", "qbs", "app-key")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := os.ReadFile(path)
	if len(strings.TrimSpace(string(key))) < 32 || strings.Contains(app.Opened, strings.TrimSpace(string(key))) {
		t.Errorf("the key has %d bytes", len(key))
	}
	t.Run("the key file is the user's to read", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no permission bits that say who may read a file")
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("the key file is %v", info.Mode())
		}
	})

	// What was handed out is no use once qbs starts again: while it was away,
	// another program could have taken its port and been sent it.
	_, port, _ = net.SplitHostPort(address)
	unused := "/?ticket=" + overviewdomain.Key(strings.TrimSpace(string(key))).Ticket(port, time.Now())
	app.stop(t)
	time.Sleep(1100 * time.Millisecond) // tickets count in whole seconds
	again := startServing(t, bin, folder)
	for what, path := range map[string]string{"the pass": "/api/overview", "an unused ticket": unused, "an artifact's address": base + "one/artifacts/ui/pic.png"} {
		if status, _, _ := again.Get(mine, path); status != http.StatusForbidden {
			t.Errorf("%s from before a restart = %d", what, status)
		}
	}
	if status, _, _ := again.Get(mine, again.Opened); status != http.StatusOK {
		t.Errorf("opening it again = %d", status)
	}
	again.stop(t)

	t.Run("a key others could read is not one any more", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no permission bits that would let others read the key")
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		third := startServing(t, bin, folder)
		stolen := overviewdomain.Key(strings.TrimSpace(string(key))).Ticket(port, time.Now())
		if status, _, _ := third.Get(third.Browser(), "/?ticket="+stolen); status != http.StatusForbidden {
			t.Errorf("a ticket signed with a key others could read = %d", status)
		}
		if now, _ := os.ReadFile(path); string(now) == string(key) {
			t.Error("the key others could read is still in use")
		}
	})
}

// A browser takes a name under localhost for ::1 as well as 127.0.0.1, so another
// user's program at the one qbs does not hold would be sent the ticket.
func TestAppHoldsBothAddressesOfItsPort(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	machine.Home(t, t.TempDir())
	var bin func() (string, error)
	address, port := "", ""
	for range 20 { // until one is free at both
		candidate, at := atUsualAddress(t)
		_, number, _ := net.SplitHostPort(at)
		other, err := net.Listen("tcp6", "[::1]:"+number)
		if err != nil {
			continue
		}
		// Built while both are held, so that neither is taken meanwhile.
		_, err = candidate()
		other.Close()
		if err != nil {
			t.Fatal(err)
		}
		bin, address, port = candidate, at, number
		break
	}
	if port == "" {
		t.Skip("no ::1 here")
	}
	app := startServing(t, bin, folder)
	if app.Address != address {
		t.Fatalf("it took %s, want %s", app.Address, address)
	}
	res, err := http.Get("http://[::1]:" + port + "/api/overview")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("::1 = %d", res.StatusCode)
	}
	app.stop(t)

	held, err := net.Listen("tcp6", "[::1]:"+port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { held.Close() })
	if elsewhere := startServing(t, bin, folder); elsewhere.Address == address {
		t.Error("it uses a port whose other address belongs to another program")
	}
}

func TestIconUsesOneAppWhenAnotherProgramHasTheUsualAddress(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	t.Run("one click after the other", func(t *testing.T) {
		i := newIcon(t)
		i.click(folder)
		i.shows(1, 1)
		i.click(folder)
		i.shows(2, 1)
		// The same folder by another name.
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(folder, link); err != nil {
			t.Skip("no links here: ", err)
		}
		i.click(link)
		i.shows(3, 1)
	})
	t.Run("two clicks at once", func(t *testing.T) {
		i := newIcon(t)
		i.click(folder)
		i.click(folder)
		i.shows(2, 1)
	})
}

func TestIconIgnoresARecordOfNoAppForItsFolder(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	real, err := filepath.EvalSymlinks(folder)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(real))
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, nothing, _ := net.SplitHostPort(free.Addr().String())
	free.Close()
	for name, port := range map[string]func(i *icon) string{
		"nothing": func(*icon) string { return nothing },
		"another program": func(i *icon) string {
			_, port, _ := net.SplitHostPort(i.address)
			return port
		},
		"another folder": func(i *icon) string {
			i.click(machine.Projects(t, map[string]string{"two/.specs/x/spec.md": "# X"}))
			i.shows(1, 1)
			for port := range i.ports() {
				return port
			}
			return ""
		},
		"no port at all": func(*icon) string { return "80@example.com" },
	} {
		t.Run(name, func(t *testing.T) {
			i := newIcon(t)
			recorded := port(i)
			before := i.running
			record := filepath.Join(os.Getenv("HOME"), ".config", "qbs", "apps", hex.EncodeToString(hash[:]))
			if err := os.MkdirAll(filepath.Dir(record), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(record, []byte(recorded+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			i.click(folder)
			i.shows(before+1, before+1)
			now, err := os.ReadFile(record)
			if port := strings.TrimSpace(string(now)); err != nil || port == recorded || i.ports()[port] != 1 {
				t.Errorf("the record says %q, %v, and windows are on %v", now, err, i.ports())
			}
			if info, err := os.Stat(record); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("the record is %v, %v", info, err)
			}
		})
	}
}

func TestBacklogLeavesAnOlderAppAtTheUsualAddressRunning(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.backlog/items/001-a.md": "---\ntitle: A\nstatus: open\n---\n"})
	project := filepath.Join(folder, "one")
	machine.Git(t, project, "init", "-q")
	machine.Home(t, t.TempDir())
	bin, address := atUsualAddress(t)
	app := startServing(t, bin, folder)
	if app.Address != address {
		t.Fatalf("it took %s, want %s", app.Address, address)
	}
	updated(t, bin)

	a, said, err := startQbs(bin, project, 2, "backlog")
	if err != nil {
		t.Fatal(err)
	}
	a.T = t
	board := &board{a, said}
	t.Cleanup(a.kill)
	if board.Address == app.Address || !strings.Contains(board.said, "Press Ctrl+C to stop.") {
		t.Errorf("beside an older app at %s it said %q", app.Address, board.said)
	}
	if status, _, _ := board.Get(board.Browser(), board.Opened); status != http.StatusOK {
		t.Errorf("%s = %d", board.Opened, status)
	}
	board.stop(t)
	_, port, _ := net.SplitHostPort(app.Address)
	if _, ok := (overviewfiles.Instances{Key: app.key}).Find(port); !ok {
		t.Error("the older app was stopped")
	}
}

func TestAppWindowReusesTheAppThatRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no google-chrome on PATH: qbs looks for Chrome in Program Files there, so no stand-in is started")
	}
	folder, programs := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"}), t.TempDir()
	machine.Home(t, t.TempDir())
	opened := machine.Program(t, programs, "google-chrome", "", "")
	t.Setenv("PATH", programs+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	bin, address := atUsualAddress(t)
	run := func() <-chan error {
		done, kill := inBackground(t, bin, "app", "--window", folder)
		t.Cleanup(kill)
		return done
	}
	ends := func(what string, done <-chan error) {
		t.Helper()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s: %v", what, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s is still running", what)
		}
	}
	_, port, _ := net.SplitHostPort(address)
	// Each window gets a ticket of its own.
	window := regexp.MustCompile(`^(--app=http://qbs\.localhost:` + port + `/\?ticket=[\w.-]+\n)+$`)
	windows := func(text string) int {
		if !window.MatchString(text) {
			t.Errorf("opened %q", text)
		}
		lines := strings.Fields(text)
		slices.Sort(lines)
		return len(slices.Compact(lines))
	}

	first := run()
	if got := machine.Eventually(t, opened, 1); windows(got) != 1 {
		t.Fatalf("opened %q", got)
	}
	ends("a second start", run())
	// Windows drops what a program started from an icon asks for when that program
	// ends first, so the window is asked for by now.
	if got, _ := os.ReadFile(opened); windows(string(got)) != 2 {
		t.Errorf("a second start ended after opening %q", got)
	}

	// After an update the old one makes way for the new.
	updated(t, bin)
	third := run()
	ends("the old one", first)
	machine.Eventually(t, opened, 3)

	if err := (overviewfiles.Instances{Key: overviewfiles.UserKey{}.Key}).Stop(port); err != nil {
		t.Error(err)
	}
	ends("the new one", third)
}
