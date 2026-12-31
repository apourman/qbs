package qbs_test

// qbs keeps versions of the notes a moment after it starts, and again and again. These tests
// check that it does not end half-way through one.

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// heldGit puts on PATH a Git that makes no version until let is called. asked returns once
// qbs has asked it for one.
func heldGit(t *testing.T) (asked, let func()) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	hold, began := filepath.Join(bin, "hold"), filepath.Join(bin, "began")
	if err := os.WriteFile(hold, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	quoted := func(path string) string { return "'" + filepath.ToSlash(path) + "'" }
	machine.Script(t, filepath.Join(bin, "git"), "#!/bin/sh\ncase \"$*\" in *fast-import*)\n : >"+quoted(began)+
		"\n while [ -f "+quoted(hold)+" ]; do sleep 0.02; done ;;\nesac\nexec "+quoted(git)+" \"$@\"\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	let = func() { _ = os.Remove(hold) } // so does the removal of bin
	t.Cleanup(let)
	asked = func() {
		t.Helper()
		if !machine.Until(func() bool { _, err := os.Stat(began); return err == nil }) {
			t.Fatal("qbs makes no version")
		}
	}
	return asked, let
}

// versionMade reports whether the notes of the project app have a version, in home.
func versionMade(home string) bool {
	repositories, _ := filepath.Glob(filepath.Join(home, ".local", "share", "qbs", "versions", "app-*.git"))
	return len(repositories) == 1 && exec.Command("git", "--git-dir", repositories[0], "rev-parse", "--quiet", "--verify", "refs/heads/main").Run() == nil
}

func TestQbsFinishesTheVersionItIsMakingBeforeItEnds(t *testing.T) {
	for name, tell := range map[string]func(t *testing.T, qbs *app){
		"asked to stop, as by a newer qbs": func(t *testing.T, qbs *app) {
			if err := (overviewfiles.Instances{Key: qbs.key}).Stop(qbs.port()); err != nil {
				t.Fatal(err)
			}
		},
		"Ctrl+C": func(t *testing.T, qbs *app) {
			if err := qbs.cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "Ctrl+C" && runtime.GOOS == "windows" {
				t.Skip("a test cannot press Ctrl+C for another program on Windows")
			}
			folder := machine.Projects(t, map[string]string{"app/.research/a.md": "# A\n"})
			home := t.TempDir()
			machine.Home(t, home)
			asked, let := heldGit(t)
			qbs := startServing(t, program, folder)
			t.Cleanup(let) // before the cleanup that stops qbs, which waits for Git
			asked()
			tell(t, qbs)
			qbs.ended = true
			ended := make(chan struct{})
			go func() {
				_ = qbs.cmd.Wait() // after Ctrl+C its code says that it was interrupted
				close(ended)
			}()
			select {
			case <-ended:
				t.Error("qbs ended while it made a version")
			case <-time.After(time.Second):
			}
			let()
			select {
			case <-ended:
			case <-time.After(machine.Patience):
				_ = qbs.cmd.Process.Kill()
				t.Fatal("qbs is still running")
			}
			if !versionMade(home) {
				t.Error("the version is not there")
			}
		})
	}
}

func TestTheVersionBeingMadeIsFinishedBeforeTheNewQbsStarts(t *testing.T) {
	var asked, let func()
	var home string
	m := newMidUpdate(t, func(c *computer) http.Handler {
		home = c.Home
		if err := os.MkdirAll(c.Path("repos", "app", ".research"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(c.Path("repos", "app", ".research", "a.md"), []byte("# A\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		asked, let = heldGit(t)
		return c
	})
	t.Cleanup(let) // before the cleanup that stops qbs, which waits for Git
	m.next()
	m.untilSays(`"restart":"1.3.0"`)
	asked()
	m.post("/api/restart", "{}")
	m.browser.Timeout = machine.Patience
	// The old one may still answer, until it makes way. Then nobody does while it makes a version.
	answered := make(chan int, 1)
	ask := func() {
		res, err := m.browser.Get("http://qbs.localhost:" + m.serving.port() + "/api/update")
		if err != nil {
			t.Error(err)
			answered <- 0
			return
		}
		res.Body.Close()
		answered <- res.StatusCode
	}
	if !machine.Until(func() bool {
		go ask()
		select {
		case status := <-answered:
			if status != http.StatusOK {
				t.Fatalf("it answers %d while it makes a version", status)
			}
			return false
		case <-time.After(time.Second):
			return true
		}
	}) {
		t.Fatal("it never makes way")
	}
	let()
	status := <-answered
	machine.Until(func() bool {
		if status == http.StatusOK { // the old one was only slow to answer
			go ask()
			status = <-answered
		}
		return status != http.StatusOK
	})
	if status != http.StatusForbidden {
		t.Errorf("the new one does not take over: %d", status)
	}
	if !versionMade(home) {
		t.Error("the version is not there")
	}
}

// The tests of the pages remove their home once their qbs has ended, so no Git of that qbs
// may still be writing there. A qbs that is killed leaves its Git to go on.
func TestThePageOfATestEndsWithNoVersionHalfMade(t *testing.T) {
	home := t.TempDir()
	made := false
	t.Run("a test with a page", func(t *testing.T) {
		folder := machine.Projects(t, map[string]string{"app/.research/a.md": "# A\n"})
		machine.Home(t, home)
		asked, let := heldGit(t)
		t.Cleanup(func() { made = versionMade(home) }) // once the page has ended its qbs
		h := page(t, program, folder)
		machine.Request(h, "GET", "/api/app", "") // which starts qbs
		asked()
		time.AfterFunc(time.Second, let)
	})
	if !made {
		t.Error("its qbs ended while it made a version")
	}
}
