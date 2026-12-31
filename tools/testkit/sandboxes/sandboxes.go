// Package sandboxes gives tests stand-ins for what qbs runs workers with: a msb whose
// sandboxes are folders of this computer, and a claude, a codex and an opencode that do what their task says.
package sandboxes

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
)

var (
	// env is what the run has before a test changes it, and here the folder of a package.
	env     = os.Environ()
	here, _ = os.Getwd()
	built   = map[string]string{}
	turn    sync.Mutex
)

// Build builds the stand-in called name, claude, codex, opencode or msb, for system, and returns its content.
func Build(t *testing.T, name, system string) []byte {
	t.Helper()
	turn.Lock()
	defer turn.Unlock()
	if built[name+system] == "" {
		path := filepath.Join(t.TempDir(), name)
		cmd := exec.Command("go", "build", "-o", path, "github.com/apourman/qbs/tools/testkit/"+name)
		cmd.Dir, cmd.Env = here, slices.Concat(env, []string{"CGO_ENABLED=0", "GOOS=" + system})
		if said, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("building the stand-in %s: %v\n%s", name, err, said)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		built[name+system] = string(data)
	}
	return []byte(built[name+system])
}

// StandIn makes sandboxes ready in dir, where qbs keeps them. Every one that qbs then starts
// is a folder below dir/boxes.
func StandIn(t *testing.T, dir string) {
	t.Helper()
	// What qbs runs in a sandbox is for Linux. Git for Windows brings enough of that.
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("there is no sh here, which the stand-in for a sandbox needs")
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	bin := filepath.Join(dir, "program", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string][]byte{
		filepath.Join(bin, "msb"+exe):      Build(t, "msb", runtime.GOOS),
		filepath.Join(bin, "claude"+exe):   Build(t, "claude", runtime.GOOS),
		filepath.Join(bin, "codex"+exe):    Build(t, "codex", runtime.GOOS),
		filepath.Join(bin, "opencode"+exe): Build(t, "opencode", runtime.GOOS),
		filepath.Join(bin, "sudo"):         []byte("#!/bin/sh\nexec \"$@\"\n"),
		// What lets the user's browser into a real one. Here it reaches the program as it is.
		filepath.Join(bin, "python3"):     []byte("#!/bin/sh\n"),
		filepath.Join(dir, "in-use.json"): []byte(`{"program":"program","image":"stand-in"}`),
	} {
		if err := os.WriteFile(path, content, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}
