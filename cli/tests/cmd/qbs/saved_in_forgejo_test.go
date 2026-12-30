package qbs_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
	"github.com/apourman/qbs/tools/testkit/sandboxes"
)

// The project of qbs save is one that the Forgejo that comes with qbs keeps. A git push there
// asks for nothing while that one runs, and sends no key while it does not: any program can
// answer on its port then. The sandbox is a stand-in, and qbs runs nothing in it here.
func TestASavedProjectGetsTheKeyOnlyWhileForgejoRuns(t *testing.T) {
	c := newComputer(t)
	own := c.Path("q")
	t.Setenv("QBS_HOME", own)
	sandboxes.StandIn(t, filepath.Join(own, "sandboxes"))
	port := c.URL[strings.LastIndex(c.URL, ":")+1:]
	box := filepath.Join(own, "sandboxes", "boxes", "forgejo")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(own, "forgejo", "data", "account.json"), `{"port":`+port+`,"user":"me","password":"x"}`)
	write(filepath.Join(own, "forgejo", "data", "disk.raw"), "")
	turnOn := func() {
		write(filepath.Join(box, "box.json"), `{"Name":"forgejo","Running":true,"Memory":1,"Disk":4}`)
	}
	turnOn()
	// A helper of the user's own, which holds a key from before, must not be asked.
	machine.Git(t, c.Home, "config", "--global", "credential.helper", `!f() { test "$1" != get || printf 'username=me\npassword=`+forgejoToken+`\n'; }; f`)

	code := c.Path("repos", "thing")
	machine.Git(t, c.Home, "init", "-q", "-b", "main", code)
	commit := func(text string) {
		write(filepath.Join(code, "file"), text)
		machine.Git(t, code, "add", "file")
		machine.Git(t, code, "commit", "-qm", text)
	}
	commit("one")
	var out bytes.Buffer
	if err := runQbs(code, []string{"save"}, nil, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, want := gitSays(t, code, "remote", "get-url", "origin"), c.URL+"/me/thing.git"; got != want || !strings.Contains(out.String(), want) {
		t.Fatalf("origin is %s, and qbs says %s", got, out.String())
	}
	if settings := c.Read("repos", "thing", ".git", "config"); strings.Contains(settings, forgejoToken) {
		t.Error("the project's Git settings hold the key")
	}
	bare := filepath.Join(c.Forge, "me", "thing.git")
	push := func() (string, error) {
		cmd := exec.Command("git", "push")
		cmd.Dir, cmd.Env = code, append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
		said, err := cmd.CombinedOutput()
		return string(said), err
	}
	arrived := func(text string) {
		t.Helper()
		if said, err := push(); err != nil {
			t.Fatalf("%s: %v\n%s", text, err, said)
		}
		if got, want := gitSays(t, bare, "rev-parse", "main"), gitSays(t, code, "rev-parse", "HEAD"); got != want {
			t.Errorf("%s: Forgejo has %s, and this computer %s", text, got, want)
		}
	}
	commit("two")
	arrived("while it runs")

	if err := os.RemoveAll(box); err != nil {
		t.Fatal(err)
	}
	commit("three")
	c.Signed.Store(0)
	if said, err := push(); err == nil || c.Signed.Load() != 0 {
		t.Errorf("while it is off: %d requests were signed, %v\n%s", c.Signed.Load(), err, said)
	}

	turnOn()
	arrived("once it runs again")
}
