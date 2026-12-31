package data_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// Temporary, for Backlog 309.
func TestProbeSecondNameOfARunningProgram(t *testing.T) {
	dir := t.TempDir()
	path, old := filepath.Join(dir, "qbs.exe"), filepath.Join(dir, "qbs-1.old")
	self, _ := os.Executable()
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, program, 0o755); err != nil {
		t.Fatal(err)
	}
	end := machine.Wait(t, path, "")
	t.Log("link:", os.Link(path, old))
	t.Log("remove the second name while it runs:", os.Remove(old))
	t.Log("link again:", os.Link(path, old))
	end()
	t.Log("remove it afterwards:", os.Remove(old))
}
