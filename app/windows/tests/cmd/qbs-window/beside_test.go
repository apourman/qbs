//go:build windows

package main_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// What only a window with its qbs beside it does. The last tests here start the real qbs, which
// QBS_PROGRAM names.

func TestEachFolderHasAWindowOfItsOwn(t *testing.T) {
	m := newMachineBeside(t)
	m.start()
	m.shows("dark=")
	first := m.place

	m.place.Folder = filepath.ToSlash(strings.ToUpper(first.Folder)) + "/"
	ends(t, m.start())

	m.place.Folder = filepath.Join(m.folder, "other code")
	m.start()
	within(t, 20*time.Second, "a window for the other folder", func() bool { return len(m.windows()) == 1 })
	other := m.windows()[0]
	t.Cleanup(func() { w32.PostMessage(other, w32.WM_CLOSE, 0, 0) })
	if m.place = first; len(m.windows()) != 1 {
		t.Errorf("%d windows for the first folder", len(m.windows()))
	}
}

func TestItSaysThatNoQbsIsBesideIt(t *testing.T) {
	m := newMachineBeside(t)
	if err := os.Remove(m.place.Program); err != nil {
		t.Fatal(err)
	}
	m.start()
	m.says("There is no qbs beside this window: " + m.place.Program + " is missing.")

	m.puts(os.Args[0], "qbs.exe")
	ends(t, m.start())
	m.shows("dark=")
}

// newMachineWithQbs has the real qbs beside the window, and a project with one piece of work.
func newMachineWithQbs(t *testing.T) *machine {
	t.Helper()
	m := newMachineBeside(t)
	m.puts(os.Getenv("QBS_PROGRAM"), "qbs.exe")
	items := filepath.Join(m.place.Folder, "recipe-box", ".backlog", "items")
	if err := os.MkdirAll(items, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(items, "001-a.md"), []byte("---\ntitle: Paste a recipe\nkind: feature\nstatus: doing\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `Get-Process qbs -ErrorAction Ignore | Where-Object Path -eq $env:QBS_STOP | Stop-Process -Force; exit 0`)
		stop.Env = append(os.Environ(), "QBS_STOP="+m.place.Program)
		if said, err := stop.CombinedOutput(); err != nil {
			t.Errorf("stop qbs: %v, %s", err, said)
		}
	})
	return m
}

// qbs is the machine's qbs, asked for an address as the window asks it.
func (m *machine) qbs() *exec.Cmd {
	cmd := exec.Command(m.place.Program, "app", "--address", m.place.Folder)
	cmd.Env = append(os.Environ(), "USERPROFILE="+m.folder)
	return cmd
}

// started is when the qbs that runs already started, which it says before this one ends.
func (m *machine) started() string {
	m.Helper()
	cmd := m.qbs()
	var said bytes.Buffer
	cmd.Stdout = &said
	if err := cmd.Start(); err != nil {
		m.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	ends(m.T, ended)
	var line struct{ Started string }
	if err := json.Unmarshal(said.Bytes(), &line); err != nil || line.Started == "" {
		m.Fatalf("qbs said %q", said.String())
	}
	return line.Started
}

func TestTheRealQbsBesideItShowsHome(t *testing.T) {
	m := newMachineWithQbs(t)
	first := m.start()
	m.says("Paste a recipe")
	started := m.started()

	ends(t, m.start())
	shown := m.windows()
	if len(shown) != 1 {
		t.Fatalf("%d windows", len(shown))
	}

	w32.PostMessage(shown[0], w32.WM_CLOSE, 0, 0)
	ends(t, first)
	if now := m.started(); now != started {
		t.Errorf("after the window closed, a qbs that started at %s answers, not that of %s", now, started)
	}
	m.start()
	m.says("Paste a recipe")
	if now := m.started(); now != started {
		t.Errorf("the window opened again on a qbs that started at %s, not on that of %s", now, started)
	}
	if asked := m.asked(); len(asked) != 0 {
		t.Errorf("WSL was asked: %q", asked)
	}
}

func TestTheRealQbsSaysWhyItCannotStart(t *testing.T) {
	m := newMachineWithQbs(t)
	m.place.Folder = filepath.Join(m.folder, "gone")
	m.start()
	m.says("there is no folder " + m.place.Folder)
}

// The window may be closed before qbs answers.
func TestTheRealQbsGoesOnWhenNobodyReadsItsLine(t *testing.T) {
	m := newMachineWithQbs(t)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := m.qbs()
	cmd.Stdout = write
	_ = read.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = write.Close()
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	// It has a port, and so writes its line, once it has written that port down.
	within(t, 20*time.Second, "qbs to start", func() bool {
		ports, _ := filepath.Glob(filepath.Join(m.folder, ".config", "qbs", "apps", strings.Repeat("?", 64)))
		return len(ports) == 1
	})
	m.started()
	select {
	case err := <-ended:
		t.Errorf("qbs ended with %v", err)
	default:
	}
}
