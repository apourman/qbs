package data_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	overviewfiles "github.com/apourman/qbs/qbs/overview/data"
)

// The message is for Windows to show, never for PowerShell to read.
func TestTellPassesTheMessageBesideTheScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("powershell.exe is stood in for by a shell script")
	}
	// Only the stand-in is on the PATH, so no box opens on this computer.
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	script := "#!/bin/sh\nfor last; do :; done\ncase $last in *injected*) exit 1 ;; esac\nprintf '%s|%s' \"$QBS_MESSAGE\" \"$WSLENV\" >'" + log + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "powershell.exe"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("WSLENV", "")
	const message = `say "$(injected)"; injected`
	if err := (overviewfiles.Desktop{}).Tell(message); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(log); string(got) != message+"|QBS_MESSAGE" {
		t.Errorf("Windows got %q", got)
	}
}
