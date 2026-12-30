package qbs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunReportsWorkingDirectoryFailure(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux is sure to lose a working directory that is removed; Windows does not let one be removed")
	}
	path, err := program()
	if err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-c", `cd "$1" && rmdir "$1" && exec "$2" init`, "sh", gone, path)
	cmd.Env = environment()
	said, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(said), "could not determine current working directory: getwd: no such file or directory") {
		t.Fatalf("qbs init said %q, %v", said, err)
	}
	if strings.Contains(string(said), "not inside a Git repository") {
		t.Fatalf("working directory failure was converted to repository error: %s", said)
	}
}
