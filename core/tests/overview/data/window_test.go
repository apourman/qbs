package data_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// Started as qbs-window.exe, the test program writes its words beside itself and ends before
// any test, as a stand-in for the window.
func init() {
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(os.Args[0]), "qbs-window.exe") {
		if err := os.WriteFile(os.Args[0]+".words", []byte(strings.Join(os.Args[1:], "|")), 0o600); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
}

func TestOwnWindowOnWindowsIsTheOneBesideQbs(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("in WSL the window is installed elsewhere, which the tests of qbs app --window cover")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	window := filepath.Join(filepath.Dir(self), "qbs-window.exe")
	const folder = `C:\my códe\`
	if (overviewfiles.Desktop{}).OwnWindow(folder) {
		t.Fatal("there is no window beside qbs, yet one was started")
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(window, program, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Remove(window + ".words")
		// Windows keeps the file of a program a moment past its end.
		machine.Until(func() bool { return os.Remove(window) == nil })
	})
	if !(overviewfiles.Desktop{}).OwnWindow(folder) {
		t.Fatal("the window beside qbs was not started")
	}
	if words, err := os.ReadFile(window + ".words"); err != nil || string(words) != folder {
		t.Errorf("the window got %q, %v; want %q", words, err, folder)
	}
}
