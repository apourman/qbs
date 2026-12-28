package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/qbs/overview/data"
)

// board is a qbs backlog that a test started.
type board struct {
	running
	// said is all it printed until it served or ended.
	said string
	done chan error
}

// openBoard runs qbs backlog in dir, where a new app would listen at address.
func openBoard(t *testing.T, dir, address string) *board {
	t.Helper()
	c := commands()
	c.Backlog.OpenBoard = overviewCommands(c.InitWorkspace, c.Backlog.FindBacklog, address).Board
	read, write := io.Pipe()
	b := &board{running: running{t: t}, done: make(chan error, 1)}
	go func() {
		err := c.Backlog.Run(nil, func() (string, error) { return dir, nil }, write)
		write.Close()
		b.done <- err
	}()
	lines := bufio.NewReader(read)
	for range 2 {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatalf("it said %q: %v, %v", b.said+line, err, <-b.done)
		}
		b.said += line
	}
	go func() { _, _ = io.Copy(io.Discard, read) }()
	b.opened = regexp.MustCompile(`http://\S+`).FindString(b.said)
	at, err := url.Parse(b.opened)
	if err != nil || at.Port() == "" {
		t.Fatalf("no address in %q: %v", b.said, err)
	}
	b.address = "127.0.0.1:" + at.Port()
	return b
}

// ends waits for the command to end.
func (b *board) ends() {
	b.t.Helper()
	select {
	case err := <-b.done:
		if err != nil {
			b.t.Error(err)
		}
	case <-time.After(10 * time.Second):
		b.t.Error("qbs backlog is still running")
	}
}

// stops stops the app the command itself serves.
func (b *board) stops() {
	b.t.Helper()
	_, port, _ := net.SplitHostPort(b.address)
	if err := stopApp(port); err != nil {
		b.t.Error("stop:", err)
	}
	b.ends()
}

// boards makes a folder of the projects called names, each a repository with an item.
func boards(t *testing.T, names ...string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	files := map[string]string{}
	for _, name := range names {
		files[name+"/.backlog/items/001-a.md"] = "---\ntitle: Plan of " + name + "\nstatus: open\n---\n"
	}
	folder := projects(t, files)
	for _, name := range names {
		runGit(t, filepath.Join(folder, name), "init", "-q")
	}
	return folder
}

func TestBacklogServesTheBoardOnlyToWhoHasItsAddress(t *testing.T) {
	folder := boards(t, "my app", ".dots")
	for name, path := range map[string]string{"my app": "/p/my%20app/", ".dots": "/p/.dots/"} {
		b := openBoard(t, filepath.Join(folder, name), "127.0.0.1:0")
		if !strings.HasPrefix(b.said, "Board of "+name+": http://qbs.localhost:") || !strings.Contains(b.said, "works once, within 10 minutes. Press Ctrl+C to stop.\n") {
			t.Errorf("it said %q", b.said)
		}
		stranger := b.browser()
		for _, path := range []string{path, path + "api/items", path + "items/001-a", path + "ui.css", "/"} {
			if status, body, _ := b.get(stranger, path); status != http.StatusForbidden || strings.Contains(body, "Plan of") {
				t.Errorf("a stranger got %s: %d %.200s", path, status, body)
			}
		}
		mine := b.browser()
		status, page, at := b.get(mine, b.opened)
		if status != http.StatusOK || !strings.Contains(page, `<base href="`+path+`">`) || !strings.HasSuffix(at, path) {
			t.Fatalf("opened %s: %d at %s: %.300s", b.opened, status, at, page)
		}
		if home := strings.Contains(page, `title="The project's page"`); home != (name == "my app") {
			t.Errorf("the board of %s links to the project's page: %v", name, home)
		}
		if status, body, _ := b.get(mine, path+"api/items"); status != http.StatusOK || !strings.Contains(body, "Plan of "+name) {
			t.Errorf("the items of %s: %d %s", name, status, body)
		}
		if status, _, _ := b.get(b.browser(), b.opened); status != http.StatusForbidden {
			t.Errorf("the address of %s works twice: %d", name, status)
		}
		for _, path := range []string{"/p/%2e%2e/", "/p/%2e%2e/api/items", "/p/%2e/api/items", "/p/..%2Fx/", "/p/.dots%2F..%2Fmy%20app/"} {
			if status, body, _ := b.get(mine, path); strings.Contains(body, "Plan of") || strings.Contains(body, "<base ") {
				t.Errorf("%s opened a board: %d %.200s", path, status, body)
			}
		}
		if status, body, _ := b.get(mine, "/api/overview"); status != http.StatusOK || strings.Contains(body, ".dots") {
			t.Errorf("Home lists the hidden project: %d %s", status, body)
		}
		b.stops()
	}
}

func TestBacklogOpensInTheAppThatRunsAlready(t *testing.T) {
	folder := boards(t, "one", "two")
	runGit(t, filepath.Join(folder, "one"), "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x")
	worktree := filepath.Join(t.TempDir(), "elsewhere")
	runGit(t, filepath.Join(folder, "one"), "worktree", "add", "-q", worktree)
	app := start(t, folder, "127.0.0.1:0")
	for dir, name := range map[string]string{filepath.Join(folder, "two"): "two", worktree: "one"} {
		b := openBoard(t, dir, "127.0.0.1:0")
		b.ends()
		if b.address != app.address || !strings.Contains(b.said, "Board of "+name+": ") || !strings.Contains(b.said, "It stops when the qbs that is already running stops.") {
			t.Errorf("beside the app at %s it said %q", app.address, b.said)
		}
		if status, page, _ := b.get(b.browser(), b.opened); status != http.StatusOK || !strings.Contains(page, `<base href="/p/`+name+`/">`) {
			t.Errorf("%s = %d %.300s", b.opened, status, page)
		}
	}
}

func TestBacklogLeavesAnOlderAppRunning(t *testing.T) {
	folder := boards(t, "one")
	app := start(t, folder, "127.0.0.1:0")
	// This program was updated since.
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chtimes(path, info.ModTime(), info.ModTime()) })

	b := openBoard(t, filepath.Join(folder, "one"), app.address)
	if b.address == app.address || !strings.Contains(b.said, "Press Ctrl+C to stop.") {
		t.Errorf("beside an older app at %s it said %q", app.address, b.said)
	}
	if status, _, _ := b.get(b.browser(), b.opened); status != http.StatusOK {
		t.Errorf("%s = %d", b.opened, status)
	}
	b.stops()
	_, port, _ := net.SplitHostPort(app.address)
	if _, ok := (overviewfiles.Instances{Key: appKey}).Find(port); !ok {
		t.Error("the older app was stopped")
	}
}
