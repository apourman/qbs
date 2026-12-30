//go:build windows

package main_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"

	"github.com/apourman/qbs/app/windows/page/data"
	"github.com/apourman/qbs/app/windows/page/domain"
)

// The tests here start the built window, which QBS_WINDOW names, with this test program in
// the place of wsl.exe, or of the qbs beside it. Each has a folder of its own for what the window keeps on Windows.

func TestMain(m *testing.M) {
	if folder := os.Getenv("QBS_STAND_IN"); folder != "" {
		standIn(folder)
		return
	}
	os.Exit(m.Run())
}

// standIn is wsl.exe with a login shell that greets and a qbs that then goes on running, or
// that qbs alone.
func standIn(folder string) {
	_ = os.WriteFile(filepath.Join(folder, fmt.Sprintf("asked-%d", os.Getpid())), []byte(windows.UTF16PtrToString(syscall.GetCommandLine())), 0o600)
	line, _ := os.ReadFile(filepath.Join(folder, "line"))
	fmt.Printf("Welcome\n%s\n", line)
	for range 600 {
		if _, err := os.Stat(filepath.Join(folder, "stop")); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// machine is a Windows with a qbs in WSL, or with one beside the window.
type machine struct {
	*testing.T
	folder string
	window string // the program that shows it
	place  domain.Place
	page   *httptest.Server
	slow   time.Duration // how long the page takes to come, set before the window starts

	lock sync.Mutex
	seen []string // what the page was asked for and what it told, in order
}

// page tells what a person would see of the window from inside it.
const page = `<!doctype html><title>stand-in</title><p>A page<script>
const tell = what => fetch('/tell?' + what, {method: 'POST'});
tell('dark=' + matchMedia('(prefers-color-scheme: dark)').matches);
// What is copied is told and not copied, since the clipboard is that of whoever runs the test.
addEventListener('copy', e => { tell('copied=' + encodeURIComponent(getSelection())); e.preventDefault(); });
let ratio = devicePixelRatio;
addEventListener('resize', () => { if (devicePixelRatio > ratio) tell('zoomed'); ratio = devicePixelRatio; });
</script>`

func newMachine(t *testing.T) *machine {
	t.Helper()
	folder, err := os.MkdirTemp("", "qbs-window-test-")
	if err != nil {
		t.Fatal(err)
	}
	m := &machine{T: t, folder: folder, window: os.Getenv("QBS_WINDOW"), place: domain.Place{Distribution: "Stand-in", Program: "/opt/my tools/qbs", Folder: "/home/me/" + filepath.Base(folder)}}
	m.page = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			http.NotFound(w, r)
			return
		}
		m.lock.Lock()
		m.seen = append(m.seen, r.Method+" "+r.URL.String())
		m.lock.Unlock()
		if r.Method == http.MethodGet {
			time.Sleep(m.slow)
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, page)
		}
	}))
	m.answer("1", m.page.URL+"/?ticket=1", "")
	m.puts(os.Args[0], "wsl.exe")
	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(folder, "stop"), nil, 0o600)
		for _, window := range m.windows() {
			w32.PostMessage(window, w32.WM_CLOSE, 0, 0)
		}
		m.page.Close()
		// Windows keeps what a program runs from or writes to, so each goes once nothing does.
		for _, one := range []string{"wsl.exe", "qbs.exe", "."} {
			within(t, 20*time.Second, "everything on Windows to end", func() bool { return os.RemoveAll(filepath.Join(folder, one)) == nil })
		}
	})
	return m
}

// newMachineBeside is a machine with the window, and its qbs beside it, in a folder of their
// own. Its wsl.exe is there to be asked by mistake.
func newMachineBeside(t *testing.T) *machine {
	t.Helper()
	m := newMachine(t)
	m.puts(m.window, "qbs-window.exe")
	m.puts(os.Args[0], "qbs.exe")
	m.window = filepath.Join(m.folder, "qbs-window.exe")
	m.place = domain.Place{Beside: true, Program: filepath.Join(m.folder, "qbs.exe"), Folder: filepath.Join(m.folder, "my code")}
	if err := os.Mkdir(m.place.Folder, 0o700); err != nil {
		t.Fatal(err)
	}
	return m
}

// atEachPlace runs test with a qbs in WSL and with one beside the window.
func atEachPlace(t *testing.T, test func(m *machine)) {
	t.Run("in WSL", func(t *testing.T) { test(newMachine(t)) })
	t.Run("beside it", func(t *testing.T) { test(newMachineBeside(t)) })
}

// puts copies the program at from into the machine's folder.
func (m *machine) puts(from, name string) {
	m.Helper()
	program, err := os.ReadFile(from)
	if err == nil {
		err = os.WriteFile(filepath.Join(m.folder, name), program, 0o700)
	}
	if err != nil {
		m.Fatal(err)
	}
}

// question is the command line that asks the machine's qbs for an address.
func (m *machine) question() string {
	if m.place.Beside {
		return syscall.EscapeArg(m.place.Program) + " app --address " + syscall.EscapeArg(m.place.Folder)
	}
	return data.Command(m.place)
}

// answer makes the qbs print a line of the contract from now on.
func (m *machine) answer(started, address, problem string) {
	m.Helper()
	line, _ := json.Marshal(map[string]any{"contract": 1, "address": address, "started": started, "problem": problem})
	if err := os.WriteFile(filepath.Join(m.folder, "line"), line, 0o600); err != nil {
		m.Fatal(err)
	}
}

// start starts the window as the icon does. The channel gets how it ended.
func (m *machine) start() chan error {
	m.Helper()
	words := []string{m.place.Distribution, m.place.Program, m.place.Folder}
	if m.place.Beside {
		words = words[2:]
	}
	cmd := exec.Command(m.window, words...)
	cmd.Env = append(os.Environ(), "QBS_STAND_IN="+m.folder, "LOCALAPPDATA="+m.folder, "USERPROFILE="+m.folder, "PATH="+m.folder+";"+os.Getenv("PATH"))
	if err := cmd.Start(); err != nil {
		m.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	m.Cleanup(func() { _ = cmd.Process.Kill() })
	return ended
}

// told returns what the page was asked for and told so far.
func (m *machine) told() []string {
	m.lock.Lock()
	defer m.lock.Unlock()
	return slices.Clone(m.seen)
}

// shows waits until the page has told what.
func (m *machine) shows(what string) {
	m.Helper()
	within(m.T, 30*time.Second, "the page to tell "+what, func() bool {
		return slices.ContainsFunc(m.told(), func(one string) bool { return strings.Contains(one, what) })
	})
}

// windows lists the windows a person sees for this machine's folder.
func (m *machine) windows() (found []w32.HWND) {
	w32.EnumWindows(syscall.NewCallback(func(window w32.HWND, _ uintptr) uintptr {
		if w32.IsWindowVisible(window) && w32.GetClassName(window) == m.place.ID() {
			found = append(found, window)
		}
		return 1
	}), 0)
	return found
}

func within(t *testing.T, limit time.Duration, what string, done func() bool) {
	t.Helper()
	for until := time.Now().Add(limit); !done(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatalf("waited %s for %s", limit, what)
		}
	}
}

func ends(t *testing.T, program chan error) {
	t.Helper()
	select {
	case err := <-program:
		if err != nil {
			t.Fatalf("it ended with %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("it did not end within 15 seconds")
	}
}
