package data_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/core/forgejo/data"
	files "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// updating is a computer with a sandbox in which each release of Forgejo changes the disk that
// it gets. "broken" does so too, and then does not answer.
type updating struct {
	shared.Sandboxes
	t       *testing.T
	offline bool
	image   string
	runs    *http.Server
	// saw is what each release found on the disk.
	saw []string
	// changed is called once a release has had the disk, unless it is nil.
	changed func()
}

const saved = "all that was saved"

func (u *updating) List(context.Context) ([]shared.MadeSandbox, error) {
	if u.image == "" {
		return nil, nil
	}
	return []shared.MadeSandbox{{Name: "forgejo", Running: true}}, nil
}

func (u *updating) Start(_ context.Context, sandbox shared.Sandbox) error {
	if u.offline && sandbox.Image != "old" {
		return errors.New("no internet")
	}
	u.image = sandbox.Image
	if len(sandbox.Ports) != 1 {
		u.t.Errorf("the sandbox of %q leaves Forgejo's port free for another program", sandbox.Image)
	}
	if len(sandbox.Disks) == 0 {
		return nil
	}
	disk, err := os.OpenFile(sandbox.Disks[0].Here, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer disk.Close()
	has := make([]byte, len(saved))
	for _, at := range parts {
		if _, err := disk.ReadAt(has, at); err != nil {
			return err
		}
		u.saw = append(u.saw, sandbox.Image+" saw "+string(has))
		if sandbox.Image != "old" {
			if _, err := disk.WriteAt([]byte("changed by "+sandbox.Image), at); err != nil {
				return err
			}
		}
	}
	if u.changed != nil {
		u.changed()
	}
	if sandbox.Image == "broken" {
		return nil
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", sandbox.Ports[0].Here))
	if err != nil {
		return err
	}
	u.runs = &http.Server{Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})}
	go func() { _ = u.runs.Serve(listener) }()
	return nil
}

func (u *updating) Run(_ context.Context, _ string, command shared.SandboxCommand) error {
	if strings.Contains(command.Args[2], "test -e") && u.image != "broken" {
		return shared.ExitCode(1)
	}
	return nil
}

func (u *updating) Stop(context.Context, string) error { return nil }

func (u *updating) Remove(context.Context, string) error {
	u.image = ""
	if u.runs != nil {
		_ = u.runs.Close()
		u.runs = nil
	}
	return nil
}

// parts are where the disk has something: most of it was never written.
var parts = []int64{0, 300 << 20, 1<<30 - 64}

// have makes the folder of a Forgejo with a disk that holds text in its parts.
func have(t *testing.T, text, release string) (dir string) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	dir = t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"account.json": fmt.Sprintf(`{"port":%d,"user":"me","password":"secret"}`, port), "release.json": release} {
		if err := os.WriteFile(filepath.Join(dir, "data", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	makeDisk(t, filepath.Join(dir, "data", "disk.raw"), text)
	return dir
}

func makeDisk(t *testing.T, path, text string) {
	t.Helper()
	disk, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	if runtime.GOOS == "windows" { // where only a file that is marked has holes, as microsandbox's disks are
		if said, err := exec.Command("fsutil", "sparse", "setflag", path).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, said)
		}
	}
	if err := disk.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	for _, at := range parts {
		if _, err := disk.WriteAt([]byte(text), at); err != nil {
			t.Fatal(err)
		}
	}
}

func holds(t *testing.T, dir, name, text string) {
	t.Helper()
	disk, err := os.Open(filepath.Join(dir, "data", name))
	if err != nil {
		t.Error(err)
		return
	}
	defer disk.Close()
	if info, err := disk.Stat(); err != nil || info.Size() != 1<<30 {
		t.Errorf("the size of %s is wrong: %v, %v", name, info, err)
	}
	for _, at := range parts {
		has := make([]byte, len(text))
		if _, err := disk.ReadAt(has, at); err != nil || string(has) != text {
			t.Errorf("%s has %q at %d, %v", name, has, at, err)
		}
	}
}

const older = `{"version":"1.0.0","image":"old"}`

func TestAnUpdateOfForgejoCopiesWhatIsSavedFirst(t *testing.T) {
	dir := have(t, saved, older)
	u := &updating{t: t}
	server := &data.Server{Sandboxes: u, Dir: dir, Newest: data.Release{Version: "1.0.10", Image: "new"}}
	if err := server.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer server.Stop(t.Context())
	if now, err := server.Release(); now.Version != "1.0.10" || now.Held != nil || now.Updating != "" || err != nil || u.image != "new" {
		t.Errorf("it is %+v from %q, %v", now, u.image, err)
	}
	holds(t, dir, "before.raw", saved)
	holds(t, dir, "disk.raw", "changed by new")
	if takes, err := files.Taken(filepath.Join(dir, "data", "before.raw")); err != nil || takes > 1<<20 {
		t.Errorf("the copy takes %d bytes, %v", takes, err)
	}
	// Kept long enough, it goes, also while Forgejo runs on.
	long := time.Now().Add(-8 * 24 * time.Hour)
	if err := errors.Join(os.Chtimes(filepath.Join(dir, "data", "before.raw"), long, long), server.Start(t.Context())); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "before.raw")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the copy is still there: ", err)
	}
}

// Without that written down the next start takes the copy for what counts, so nothing may be
// saved in the newer one.
func TestAnUpdateOfForgejoThatCannotBeWrittenDownGoesBack(t *testing.T) {
	dir := have(t, saved, older)
	u := &updating{t: t}
	u.changed = func() {
		if err := os.MkdirAll(filepath.Join(dir, "data", "release.json.new"), 0o700); err != nil {
			t.Error(err)
		}
	}
	server := &data.Server{Sandboxes: u, Dir: dir, Newest: data.Release{Version: "1.0.10", Image: "new"}}
	if err := server.Start(t.Context()); err == nil || u.image != "" {
		t.Errorf("it runs %q, %v", u.image, err)
	}
	holds(t, dir, "disk.raw", saved)
}

func TestAnUpdateOfForgejoThatFailsGoesBack(t *testing.T) {
	for name, u := range map[string]*updating{"does not start": {}, "without internet": {offline: true}} {
		t.Run(name, func(t *testing.T) {
			dir := have(t, saved, older)
			u.t = t
			server := &data.Server{Sandboxes: u, Dir: dir, Newest: data.Release{Version: "2.0.0", Image: "broken"}}
			for range 2 { // the second start does not try again so soon
				u.saw = nil
				if err := server.Start(t.Context()); err != nil {
					t.Fatal(err)
				}
				if now, err := server.Release(); now.Version != "1.0.0" || now.Held == nil || now.Held.Version != "2.0.0" || err != nil || u.image != "old" {
					t.Errorf("it is %+v from %q, %v", now, u.image, err)
				}
				holds(t, dir, "disk.raw", saved)
				if now, _ := server.Release(); now.Held != nil && strings.Contains(now.Held.Why, "last said") {
					t.Errorf("its log is in why: %q", now.Held.Why)
				}
				if err := server.Stop(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			if len(u.saw) != len(parts) {
				t.Errorf("the second start ran %q", u.saw)
			}
			// A qbs with a newer one tries that at once.
			u.offline = false
			server.Newest = data.Release{Version: "2.0.1", Image: "new"}
			if err := server.Start(t.Context()); err != nil || u.image != "new" {
				t.Errorf("the next one: %q, %v", u.image, err)
			}
			_ = server.Stop(t.Context())
		})
	}
}

// qbs or the computer can end while a newer Forgejo changes what is saved.
func TestAnUpdateOfForgejoThatWasCutOffBeginsAnew(t *testing.T) {
	const begun = `{"version":"1.0.0","image":"old","next":{"version":"1.0.10","image":"new"}}`
	newest := data.Release{Version: "1.0.10", Image: "new"}
	t.Run("half done", func(t *testing.T) {
		dir := have(t, "half of the changes", begun)
		makeDisk(t, filepath.Join(dir, "data", "before.raw"), saved)
		u := &updating{t: t}
		server := &data.Server{Sandboxes: u, Dir: dir, Newest: newest}
		if err := server.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		defer server.Stop(t.Context())
		if len(u.saw) == 0 || u.saw[0] != "new saw "+saved {
			t.Errorf("the update found %q", u.saw)
		}
	})
	t.Run("done, but not written down", func(t *testing.T) {
		dir := have(t, saved, begun)
		makeDisk(t, filepath.Join(dir, "data", "before.raw"), "older")
		u := &updating{t: t}
		server := &data.Server{Sandboxes: u, Dir: dir, Newest: newest}
		account, err := server.Account()
		if err != nil {
			t.Fatal(err)
		}
		if err := u.Start(t.Context(), shared.Sandbox{Image: "new", Disks: []shared.SandboxDisk{{Here: filepath.Join(dir, "data", "disk.raw")}}, Ports: []shared.SandboxPort{{Here: account.Port}}}); err != nil {
			t.Fatal(err)
		}
		if err := server.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		defer server.Stop(t.Context())
		if now, err := server.Release(); now.Version != "1.0.10" || err != nil {
			t.Errorf("it is %+v, %v", now, err)
		}
		holds(t, dir, "disk.raw", "changed by new")
	})
	t.Run("by ending qbs", func(t *testing.T) {
		dir := have(t, saved, older)
		ctx, cancel := context.WithCancel(t.Context())
		u := &updating{t: t, changed: cancel}
		server := &data.Server{Sandboxes: u, Dir: dir, Newest: data.Release{Version: "2.0.0", Image: "broken"}}
		if err := server.Start(ctx); !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
		if now, err := server.Release(); now.Version != "1.0.0" || now.Held != nil || err != nil {
			t.Errorf("it is %+v, %v", now, err)
		}
		holds(t, dir, "disk.raw", saved)
	})
}
