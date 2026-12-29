package qbs_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/qbs/tests/machine"
)

// windows is a stand-in for the Windows around WSL.
type windows struct {
	folder string // where this user's own programs are kept in it
	asked  string // what PowerShell was started with
	edge   string // written when Edge is started
}

func standInWindows(t *testing.T) windows {
	t.Helper()
	bin, drive := t.TempDir(), t.TempDir()
	edge := filepath.Join(drive, "Program Files", "Microsoft", "Edge", "Application")
	if err := os.MkdirAll(edge, 0o755); err != nil {
		t.Fatal(err)
	}
	w := windows{folder: filepath.Join(drive, "Local"), edge: machine.Program(t, edge, "msedge.exe", "", "")}
	machine.Program(t, bin, "wslpath", "", `case "$1 $2" in '-u C:\') echo '`+drive+`' ;; '-u C:\Local') echo '`+w.folder+`' ;; *) echo "W:$2" ;; esac`)
	w.asked = machine.Program(t, bin, "powershell.exe", "QBS_PROGRAM QBS_ARGUMENTS WSLENV", `case "$*" in *GetFolderPath*Local*) printf 'C:\\Local\r\n' ;; *) printf 'C:\\Start\\qbs.lnk\r\n' ;; esac`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	return w
}

// icons returns what the Start menu's icon was made to start, each time it was made.
func (w windows) icons(t *testing.T) (icons []string) {
	t.Helper()
	asked, err := os.ReadFile(w.asked)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(asked)) {
		if arguments, ok := strings.CutPrefix(line, "QBS_ARGUMENTS="); ok && strings.TrimSpace(arguments) != "" {
			icons = append(icons, strings.TrimSpace(arguments))
		}
	}
	return icons
}

// sums is the SHA256SUMS of a release with files.
func sums(files map[string]string) string {
	list := ""
	for name, file := range files {
		list += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(file)), name)
	}
	return list
}

func TestAppIconInstallsTheWindowOfThisRelease(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"my repos/one/.specs/x/spec.md": "# X"})
	repos := filepath.Join(folder, "my repos")
	w := standInWindows(t)
	name := "qbs-window_" + version + "_windows_" + runtime.GOARCH + ".exe"
	windowThat := func(says string) string { return "#!/bin/sh\necho " + says + " \"$@\" >>\"$0.log\"\n" }
	release := machine.Releases(t, version, nil)
	publish := func(file string) {
		release.Files = map[string]string{name: file, "qbs-window_" + version + "_windows_other.exe": "another processor's"}
		release.Files["SHA256SUMS"] = sums(release.Files)
	}
	var said bytes.Buffer
	run := func(option string) error {
		said.Reset()
		return runQbs(folder, []string{"app", option, repos}, nil, &said, io.Discard)
	}
	installed := filepath.Join(w.folder, "qbs", "qbs-window.exe")
	holds := func(want string) {
		t.Helper()
		if got, err := os.ReadFile(installed); err != nil || string(got) != want {
			t.Errorf("the installed window is %q, %v; want %q", got, err, want)
		}
		if left, _ := filepath.Glob(filepath.Join(w.folder, "qbs", "qbs-window-*")); len(left) > 0 {
			t.Errorf("left over: %q", left)
		}
	}

	publish(windowThat("first"))
	if err := run("--icon"); err != nil {
		t.Fatal(err)
	}
	holds(windowThat("first"))
	qbs, err := program()
	if err != nil {
		t.Fatal(err)
	}
	asked, _ := os.ReadFile(w.asked)
	for _, want := range []string{"QBS_PROGRAM=W:" + installed + "\n", `QBS_ARGUMENTS=Ubuntu "` + qbs + `" "` + repos + `"` + "\n", "QBS_PROGRAM:QBS_ARGUMENTS"} {
		if !strings.Contains(string(asked), want) {
			t.Errorf("no %q in\n%s", want, asked)
		}
	}
	if strings.Contains(said.String(), "browser") {
		t.Errorf("said %q", said.String())
	}
	if notices, err := os.ReadFile(filepath.Join(w.folder, "qbs", "THIRD_PARTY_NOTICES.md")); err != nil || !bytes.Contains(notices, []byte("Wails")) {
		t.Errorf("the licences beside it: %v", err)
	}

	publish(windowThat("second"))
	if err := run("--icon"); err != nil {
		t.Fatal(err)
	}
	holds(windowThat("second"))

	// One that is not what the release lists.
	icons := len(w.icons(t))
	for _, list := range []string{sums(map[string]string{name: "genuine"}), sums(map[string]string{"another": "file"})} {
		release.Files = map[string]string{name: windowThat("changed"), "SHA256SUMS": list}
		if err := run("--icon"); err == nil || !strings.Contains(err.Error(), "checksum") || said.Len() > 0 {
			t.Errorf("with a wrong checksum: %v, and it said %q", err, said.String())
		}
	}
	holds(windowThat("second"))
	if now := w.icons(t); len(now) != icons {
		t.Errorf("a wrong checksum changed the icon to start %q", now[len(now)-1])
	}

	// The window is started as the icon starts it.
	serving, _, err := startQbs(program, folder, 1, "app", "--window", repos)
	if err != nil {
		t.Fatal(err)
	}
	serving.T = t
	defer serving.stop(t)
	if got, want := machine.Eventually(t, installed+".log", 1), "second Ubuntu "+qbs+" "+repos+"\n"; got != want {
		t.Errorf("--window started the window with %q, want %q", got, want)
	}
	if _, err := os.Stat(w.edge); err == nil {
		t.Error("--window opened the browser too")
	}

	// A release without one, as those before the window were.
	release.Files = nil
	if err := run("--icon"); err != nil {
		t.Fatal(err)
	}
	if now := w.icons(t); !strings.Contains(now[len(now)-1], `"--from-icon"`) || !strings.Contains(said.String(), "404") {
		t.Errorf("the icon starts %q, and qbs said %q", now[len(now)-1], said.String())
	}
	// That icon opens the browser, though a window is still there.
	if err := run("--from-icon"); err != nil {
		t.Fatal(err)
	}
	if opened := machine.Eventually(t, w.edge, 1); !strings.Contains(opened, "--app=") {
		t.Errorf("Edge was started with %q", opened)
	}
}

// The browser shows the page when no window is installed, and for a folder whose name a shell
// could take for more than that.
func TestAppWindowInWSLFallsBackToTheBrowser(t *testing.T) {
	folder := machine.Projects(t, map[string]string{"one/.specs/x/spec.md": "# X", `x\';touch gone;#/one/.specs/x/spec.md`: "# X"})
	for name, installed := range map[string]bool{"": false, `x\';touch gone;#`: true} {
		w := standInWindows(t)
		var own string
		if installed {
			at := filepath.Join(w.folder, "qbs")
			if err := os.MkdirAll(at, 0o755); err != nil {
				t.Fatal(err)
			}
			own = machine.Program(t, at, "qbs-window.exe", "", "")
		}
		serving, _, err := startQbs(program, folder, 1, "app", "--window", filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		serving.T = t
		if opened := machine.Eventually(t, w.edge, 1); !strings.Contains(opened, "--app=") {
			t.Errorf("%q: Edge was started with %q", name, opened)
		}
		if _, err := os.Stat(own); err == nil {
			t.Errorf("%q was handed to qbs's own window", name)
		}
		serving.stop(t)
	}
}
