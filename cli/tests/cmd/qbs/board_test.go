package qbs_test

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// board is a qbs backlog that a test started.
type board struct {
	*app
	// said is all it printed until it served or ended.
	said string
}

// openBoard runs qbs backlog in dir.
func openBoard(t *testing.T, dir string) *board {
	t.Helper()
	a, said, err := startQbs(program, dir, 2, "backlog")
	if err != nil {
		t.Fatal(err)
	}
	a.T = t
	t.Cleanup(a.kill)
	return &board{a, said}
}

// boards makes a folder of the projects called names, each a repository with an item.
func boards(t *testing.T, names ...string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	files := map[string]string{}
	for _, name := range names {
		files[name+"/.backlog/items/001-a.md"] = "---\ntitle: Plan of " + name + "\nstatus: open\n---\n"
	}
	folder := machine.Projects(t, files)
	for _, name := range names {
		machine.Git(t, filepath.Join(folder, name), "init", "-q")
	}
	return folder
}

func TestBacklogServesTheBoardOnlyToWhoHasItsAddress(t *testing.T) {
	folder := boards(t, "my app", ".dots")
	for name, path := range map[string]string{"my app": "/p/my%20app/", ".dots": "/p/.dots/"} {
		b := openBoard(t, filepath.Join(folder, name))
		if !strings.HasPrefix(b.said, "Board of "+name+": http://qbs.localhost:") || !strings.Contains(b.said, "works once, within 10 minutes. Press Ctrl+C to stop.\n") {
			t.Errorf("it said %q", b.said)
		}
		stranger := b.Browser()
		for _, path := range []string{path, path + "api/items", path + "items/001-a", path + "ui.css", "/"} {
			if status, body, _ := b.Get(stranger, path); status != http.StatusForbidden || strings.Contains(body, "Plan of") {
				t.Errorf("a stranger got %s: %d %.200s", path, status, body)
			}
		}
		mine := b.Browser()
		status, page, at := b.Get(mine, b.Opened)
		if status != http.StatusOK || !strings.Contains(page, `<base href="`+path+`">`) || !strings.HasSuffix(at, path) {
			t.Fatalf("opened %s: %d at %s: %.300s", b.Opened, status, at, page)
		}
		if home := strings.Contains(page, `title="The project's page"`); home != (name == "my app") {
			t.Errorf("the board of %s links to the project's page: %v", name, home)
		}
		if status, body, _ := b.Get(mine, path+"api/items"); status != http.StatusOK || !strings.Contains(body, "Plan of "+name) {
			t.Errorf("the items of %s: %d %s", name, status, body)
		}
		if status, _, _ := b.Get(b.Browser(), b.Opened); status != http.StatusForbidden {
			t.Errorf("the address of %s works twice: %d", name, status)
		}
		for _, path := range []string{"/p/%2e%2e/", "/p/%2e%2e/api/items", "/p/%2e/api/items", "/p/..%2Fx/", "/p/.dots%2F..%2Fmy%20app/"} {
			if status, body, _ := b.Get(mine, path); strings.Contains(body, "Plan of") || strings.Contains(body, "<base ") {
				t.Errorf("%s opened a board: %d %.200s", path, status, body)
			}
		}
		if status, body, _ := b.Get(mine, "/api/overview"); status != http.StatusOK || strings.Contains(body, ".dots") {
			t.Errorf("Home lists the hidden project: %d %s", status, body)
		}
		b.stop(t)
	}
}

func TestBacklogOpensInTheAppThatRunsAlready(t *testing.T) {
	folder := boards(t, "one", "two")
	machine.Git(t, filepath.Join(folder, "one"), "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x")
	worktree := filepath.Join(t.TempDir(), "elsewhere")
	machine.Git(t, filepath.Join(folder, "one"), "worktree", "add", "-q", worktree)
	running := startServing(t, program, folder)
	for dir, name := range map[string]string{filepath.Join(folder, "two"): "two", worktree: "one"} {
		b := openBoard(t, dir)
		b.ends(t)
		if b.Address != running.Address || !strings.Contains(b.said, "Board of "+name+": ") || !strings.Contains(b.said, "It stops when the qbs that is already running stops.") {
			t.Errorf("beside the app at %s it said %q", running.Address, b.said)
		}
		if status, page, _ := b.Get(b.Browser(), b.Opened); status != http.StatusOK || !strings.Contains(page, `<base href="/p/`+name+`/">`) {
			t.Errorf("%s = %d %.300s", b.Opened, status, page)
		}
	}
}

func TestBacklogLeavesAnOlderAppRunning(t *testing.T) {
	folder := boards(t, "one")
	running := startServing(t, program, folder)
	// This program was updated since.
	path, err := program()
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

	b := openBoard(t, filepath.Join(folder, "one"))
	if b.Address == running.Address || !strings.Contains(b.said, "Press Ctrl+C to stop.") {
		t.Errorf("beside an older app at %s it said %q", running.Address, b.said)
	}
	if status, _, _ := b.Get(b.Browser(), b.Opened); status != http.StatusOK {
		t.Errorf("%s = %d", b.Opened, status)
	}
	b.stop(t)
	_, port, _ := net.SplitHostPort(running.Address)
	if _, ok := (overviewfiles.Instances{Key: running.key}).Find(port); !ok {
		t.Error("the older app was stopped")
	}
}
