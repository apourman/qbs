package data_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	"github.com/apourman/qbs/tools/testkit/machine"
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

func TestAppWindowStartsNoProgramOfAnotherUser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no wslpath: this stands in for Windows from WSL, with drives that are folders")
	}
	bin, drive := t.TempDir(), t.TempDir()
	machine.Program(t, bin, "wslpath", "", `case $2 in 'C:\') echo '`+drive+`' ;; 'C:\Users\me\Local') echo '`+drive+`/Users/me/AppData/Local' ;; *) echo . ;; esac`)
	windows := machine.Program(t, bin, "powershell.exe", "", `printf 'C:\\Users\\me\\Local\r\n'`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	browser := func(folder, name string) string {
		if err := os.MkdirAll(filepath.Join(drive, folder), 0o755); err != nil {
			t.Fatal(err)
		}
		return machine.Program(t, filepath.Join(drive, folder), name, "", "")
	}
	open := func(want string) {
		t.Helper()
		_ = os.Remove(want)
		if !(overviewfiles.Desktop{}).Window("http://qbs.localhost") {
			t.Error("no window was opened")
		}
		machine.Eventually(t, want, 1)
	}

	another := browser("Users/another/AppData/Local/Google/Chrome/Application", "chrome.exe")
	open(browser("Program Files (x86)/Microsoft/Edge/Application", "msedge.exe"))
	open(browser("Users/me/AppData/Local/Google/Chrome/Application", "chrome.exe"))
	if _, err := os.Stat(another); err == nil {
		t.Error("it started what another user of this computer put in their folder")
	}
	// Windows takes a moment to answer, so it is asked only when it has to be.
	_ = os.Remove(windows)
	open(browser("Program Files/Google/Chrome/Application", "chrome.exe"))
	if _, err := os.Stat(windows); err == nil {
		t.Error("it asked Windows for the user's folder without a need")
	}
}
