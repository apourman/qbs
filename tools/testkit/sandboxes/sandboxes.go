// Package sandboxes gives tests stand-ins for what qbs runs workers with: a msb whose
// sandboxes are folders of this computer, and a claude that does what its task says.
package sandboxes

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// Build builds the stand-in called name, claude or msb, for system, and returns its content.
func Build(t *testing.T, name, system string) []byte {
	t.Helper()
	turn.Lock()
	defer turn.Unlock()
	if built[name+system] == "" {
		path := filepath.Join(t.TempDir(), name)
		cmd := exec.Command("go", "build", "-o", path, "github.com/apourman/qbs/tools/testkit/"+name)
		cmd.Dir, cmd.Env = here, append(env[:len(env):len(env)], "CGO_ENABLED=0", "GOOS="+system)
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
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in runs what belongs in Linux on this computer; TestARealSandbox has a worker on Windows")
	}
	bin := filepath.Join(dir, "program", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string][]byte{
		filepath.Join(bin, "msb"):         Build(t, "msb", runtime.GOOS),
		filepath.Join(bin, "claude"):      Build(t, "claude", runtime.GOOS),
		filepath.Join(bin, "sudo"):        []byte("#!/bin/sh\nexec \"$@\"\n"),
		filepath.Join(dir, "in-use.json"): []byte(`{"program":"program","image":"stand-in"}`),
	} {
		if err := os.WriteFile(path, content, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}
