package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/qbs/overview/data"
)

// icon is the qbs icon of a computer where another program holds the usual address.
type icon struct {
	t       *testing.T
	address string
	opened  string // what the browser was started with
	ended   chan error
	running int
}

func newIcon(t *testing.T) *icon {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	other := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(other.Close)
	i := &icon{t: t, address: other.Listener.Addr().String(), opened: program(t, bin, "google-chrome", "", ""), ended: make(chan error, 10)}
	t.Cleanup(func() {
		for port := range i.ports() {
			if err := stopApp(port); err != nil {
				t.Error(err)
			}
		}
		for ; i.running > 0; i.running-- {
			i.end()
		}
	})
	return i
}

// click runs what the icon runs.
func (i *icon) click(folder string) {
	c := commands()
	c.Overview = overviewCommands(c.InitWorkspace, c.Backlog.FindBacklog, i.address)
	i.running++
	go func() {
		i.ended <- c.Overview.Run([]string{"--window", folder}, func() (string, error) { return folder, nil }, io.Discard)
	}()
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
	eventually(i.t, i.opened, windows)
	for ; i.running > servers; i.running-- {
		i.end()
	}
	if got := i.ports(); len(got) != servers {
		i.t.Errorf("windows on %v, want %d server", got, servers)
	}
}

func TestIconUsesOneAppWhenAnotherProgramHasTheUsualAddress(t *testing.T) {
	folder := projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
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
	folder := projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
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
			i.click(projects(t, map[string]string{"two/.specs/x/spec.md": "# X"}))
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

func stopApp(port string) error {
	return overviewfiles.Instances{Key: appKey}.Stop(port)
}
