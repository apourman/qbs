package qbs_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// The icon is that of a qbs on Windows, which keeps it unless the answer is yes.
func TestAppIconInWSLAsksBeforeItTakesTheIconOfQbsOnWindows(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X"})
	w := standInWindows(t)
	bin := t.TempDir()
	asked := machine.Program(t, bin, "powershell.exe", "QBS_NAME QBS_PROGRAM QBS_ARGUMENTS", `case "$*" in *GetFolderPath*Local*) printf 'C:\\Local\r\n' ;; *'Out.Write("found"'*) printf '%s\n%s\n%s' found 'C:\Users\me\AppData\Local\Programs\qbs\qbs-window.exe' '"C:\code"' ;; *) printf 'C:\\Start\\qbs.lnk\r\n' ;; esac`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	name := "qbs-window_" + version + "_windows_" + runtime.GOARCH + ".exe"
	files := map[string]string{name: "window"}
	machine.Releases(t, version, map[string]string{name: "window", "SHA256SUMS": sums(files)})

	const question = "The qbs icon in your Start menu opens qbs on Windows. Should it open this qbs in WSL instead? [y/N] "
	for _, c := range []struct {
		answer string
		taken  bool
		says   string
	}{
		{"", false, "still opens qbs on Windows. This qbs opens with: qbs app --window"},
		{"\n", false, "still opens qbs on Windows"},
		{"y\n", true, "qbs on Windows still opens with: qbs app --window"},
	} {
		_ = os.Remove(asked)
		installed := filepath.Join(w.folder, "qbs", "qbs-window.exe")
		_ = os.Remove(installed)
		var said bytes.Buffer
		if err := runQbs(folder, []string{"app", "--icon", folder}, strings.NewReader(c.answer), &said, io.Discard); err != nil {
			t.Fatalf("answered %q: %v", c.answer, err)
		}
		if !strings.HasPrefix(said.String(), question) || !strings.Contains(said.String(), c.says) {
			t.Errorf("answered %q: said %q", c.answer, said.String())
		}
		calls, err := os.ReadFile(asked)
		if err != nil {
			t.Fatal(err)
		}
		if pointed := strings.Contains(string(calls), "QBS_ARGUMENTS=Ubuntu "); pointed != c.taken {
			t.Errorf("answered %q: the icon was changed: %v, want %v", c.answer, pointed, c.taken)
		}
		// Either way this qbs has its window, for qbs app --window.
		if got, err := os.ReadFile(installed); err != nil || string(got) != "window" {
			t.Errorf("answered %q: the installed window is %q, %v", c.answer, got, err)
		}
	}
}
