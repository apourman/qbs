package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	overviewfiles "github.com/apourman/qbs/qbs/overview/data"
	overviewcli "github.com/apourman/qbs/qbs/overview/presentation"
	web "github.com/apourman/qbs/qbs/shared/presentation"
)

// program puts a program called name on PATH that writes its arguments, and those
// environment variables named in show, to a file. It returns that file.
func program(t *testing.T, bin, name, show, does string) string {
	t.Helper()
	log := filepath.Join(bin, name+".log")
	// It takes a moment to start, as programs do.
	script := "#!/bin/sh\nsleep 0.2\n{ printf '%s\\n' \"$@\"; for v in " + show + "; do eval \"echo $v=\\$$v\"; done; } >>'" + log + "'\n" + does + "\n"
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return log
}

// eventually waits for a file to hold n lines, since programs start on their own.
func eventually(t *testing.T, path string, n int) string {
	t.Helper()
	for range 200 {
		if data, _ := os.ReadFile(path); bytes.Count(data, []byte("\n")) >= n {
			return string(data)
		}
		time.Sleep(10 * time.Millisecond)
	}
	data, _ := os.ReadFile(path)
	t.Fatalf("%s has %q, want %d lines", path, data, n)
	return ""
}

func TestAppWindowReusesTheAppThatRuns(t *testing.T) {
	folder, bin := projects(t, map[string]string{"one/.specs/x/spec.md": "# X"}), t.TempDir()
	t.Setenv("HOME", t.TempDir())
	opened := program(t, bin, "google-chrome", "", "")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := free.Addr().String()
	free.Close()
	c := commands()
	c.Overview = overviewCommands(c.InitWorkspace, c.Backlog.FindBacklog, address)
	cwd := func() (string, error) { return folder, nil }
	run := func() chan error {
		done := make(chan error, 1)
		go func() { done <- c.Overview.Run([]string{"--window", folder}, cwd, io.Discard) }()
		return done
	}
	ends := func(what string, done chan error) {
		t.Helper()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s: %v", what, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s is still running", what)
		}
	}
	_, port, _ := net.SplitHostPort(address)
	// Each window gets a ticket of its own.
	window := regexp.MustCompile(`^(--app=http://qbs\.localhost:` + port + `/\?ticket=[\w.-]+\n)+$`)
	windows := func(text string) int {
		if !window.MatchString(text) {
			t.Errorf("opened %q", text)
		}
		lines := strings.Fields(text)
		slices.Sort(lines)
		return len(slices.Compact(lines))
	}

	first := run()
	if got := eventually(t, opened, 1); windows(got) != 1 {
		t.Fatalf("opened %q", got)
	}
	ends("a second start", run())
	// Windows drops what a program started from an icon asks for when that program
	// ends first, so the window is asked for by now.
	if got, _ := os.ReadFile(opened); windows(string(got)) != 2 {
		t.Errorf("a second start ended after opening %q", got)
	}

	// After an update the old one makes way for the new.
	at, _ := os.Executable()
	info, err := os.Stat(at)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(at, later, later); err != nil {
		t.Skip("cannot change when the program was built: ", err)
	}
	third := run()
	ends("the old one", first)
	eventually(t, opened, 3)
	if err := os.Chtimes(at, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	if err := (overviewfiles.Instances{Key: appKey}).Stop(port); err != nil {
		t.Error(err)
	}
	ends("the new one", third)
}

func TestAppWindowStartsNoProgramOfAnotherUser(t *testing.T) {
	bin, drive := t.TempDir(), t.TempDir()
	program(t, bin, "wslpath", "", `case $2 in 'C:\') echo '`+drive+`' ;; 'C:\Users\me\Local') echo '`+drive+`/Users/me/AppData/Local' ;; *) echo . ;; esac`)
	windows := program(t, bin, "powershell.exe", "", `printf 'C:\\Users\\me\\Local\r\n'`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	browser := func(folder, name string) string {
		if err := os.MkdirAll(filepath.Join(drive, folder), 0o755); err != nil {
			t.Fatal(err)
		}
		return program(t, filepath.Join(drive, folder), name, "", "")
	}
	open := func(want string) {
		t.Helper()
		_ = os.Remove(want)
		if !(overviewfiles.Desktop{}).Window("http://qbs.localhost") {
			t.Error("no window was opened")
		}
		eventually(t, want, 1)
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

func TestAppIconStartsThisProgramInWSL(t *testing.T) {
	folder, bin, windows := projects(t, map[string]string{"my repos/one/.specs/x/spec.md": "# X"}), t.TempDir(), t.TempDir()
	repos := filepath.Join(folder, "my repos")
	program(t, bin, "wslpath", "", `case $2 in 'C:\Users\me\Local') echo '`+windows+`' ;; *) echo "W:$2" ;; esac`)
	asked := program(t, bin, "powershell.exe", "QBS_ICON QBS_ARGUMENTS WSLENV", `case "$*" in *GetFolderPath*Local*) printf 'C:\\Users\\me\\Local\r\n' ;; *) printf 'C:\\Start\\qbs.lnk\r\n' ;; esac`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	var out bytes.Buffer
	c := commands()
	cwd := func() (string, error) { return folder, nil }
	if err := c.Overview.Run([]string{"--icon", "my repos"}, cwd, &out); err != nil {
		t.Fatal(err)
	}
	program, _ := os.Executable()
	said := eventually(t, asked, 1)
	for _, want := range []string{
		`QBS_ARGUMENTS=-d Ubuntu --cd "~" --shell-type login -- "` + program + `" "app" "--from-icon" "` + repos + `"`,
		"QBS_ICON=W:" + filepath.Join(windows, "qbs", "qbs.ico"), "wslg.exe",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("no %q in\n%s", want, said)
		}
	}
	if !strings.Contains(out.String(), "Start menu") || !strings.Contains(out.String(), repos) {
		t.Errorf("said %q", out.String())
	}
	ico, err := os.ReadFile(filepath.Join(windows, "qbs", "qbs.ico"))
	if err != nil {
		t.Fatal(err)
	}
	if at := binary.LittleEndian.Uint32(ico[18:]); int(at) != 22 || !bytes.Equal(ico[at:], web.Icon) {
		t.Errorf("the icon file does not hold the icon: it starts at %d", at)
	}

	// Ubuntu's shell reads the command, so a name must not mean something to it.
	odd := filepath.Join(folder, "a$HOME")
	if err := os.Mkdir(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := c.Overview.Run([]string{"--icon", odd}, cwd, io.Discard); err == nil || !strings.Contains(err.Error(), "$") {
		t.Errorf("a folder with $ in its name: %v", err)
	}
	if err := c.Overview.Run([]string{"--nonsense"}, cwd, io.Discard); err == nil {
		t.Error("an unknown option was taken")
	}
}

func TestAppIconIsInTheMenuOfALinuxDesktop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux desktops read these files")
	}
	home := projects(t, map[string]string{"my repos/one/.specs/x/spec.md": "# X"})
	repos := filepath.Join(home, "my repos")
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("WSL_DISTRO_NAME", "")
	cwd := func() (string, error) { return home, nil }
	program, _ := os.Executable()
	for _, data := range []string{filepath.Join(home, ".local", "share"), filepath.Join(home, "data")} {
		var out bytes.Buffer
		if err := commands().Overview.Run([]string{"--icon", repos}, cwd, &out); err != nil {
			t.Fatal(err)
		}
		icon := filepath.Join(data, "icons", "hicolor", "256x256", "apps", "qbs.png")
		entry, err := os.ReadFile(filepath.Join(data, "applications", "qbs.desktop"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"[Desktop Entry]\n", "\nType=Application\n", "\nName=qbs\n", "\nTerminal=false\n", "\nIcon=" + icon + "\n", `
Exec="` + program + `" "app" "--from-icon" "` + repos + `"
`} {
			if !strings.Contains(string(entry), want) {
				t.Errorf("no %q in\n%s", want, entry)
			}
		}
		if png, _ := os.ReadFile(icon); !bytes.Equal(png, web.Icon) {
			t.Error("the icon is not qbs's")
		}
		if !strings.Contains(out.String(), "menu") {
			t.Errorf("said %q", out.String())
		}
		t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data")) // for the second time round
	}
}

func TestAppPagesHaveTheIcon(t *testing.T) {
	page := commands().Overview.Open(projects(t, map[string]string{"one/.backlog/items/001-a.md": "---\ntitle: A\n---\n"}))
	h := overviewcli.Handler(page)
	for _, path := range []string{"/icon.png", "/p/one/icon.png"} {
		if icon := request(h, "GET", "http://localhost"+path, ""); !bytes.Equal(icon.Body.Bytes(), web.Icon) {
			t.Errorf("%s = %d", path, icon.Code)
		}
	}
}
