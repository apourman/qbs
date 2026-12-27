package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	c.Overview = overviewCommands(c.Workspace, address)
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
	window := "--app=http://localhost:" + port + "/\n"

	first := run()
	if got := eventually(t, opened, 1); got != window {
		t.Fatalf("opened %q, want %q", got, window)
	}
	ends("a second start", run())
	// Windows drops what a program started from an icon asks for when that program
	// ends first, so the window is asked for by now.
	if got, _ := os.ReadFile(opened); string(got) != window+window {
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

	res, err := http.Post("http://"+address+"/api/stop", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("another website could stop qbs: %d", res.StatusCode)
	}
	if res, err = http.Post("http://"+address+"/api/stop", "application/json", strings.NewReader("{}")); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	ends("the new one", third)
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
		`QBS_ARGUMENTS=-d Ubuntu --cd "~" --shell-type login -- "` + program + `" "app" "--window" "` + repos + `"`,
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
	t.Setenv("WSL_DISTRO_NAME", "")
	if err := c.Overview.Run([]string{"--icon"}, cwd, io.Discard); err == nil || !strings.Contains(err.Error(), "--window") {
		t.Errorf("outside WSL: %v", err)
	}
	if err := c.Overview.Run([]string{"--nonsense"}, cwd, io.Discard); err == nil {
		t.Error("an unknown option was taken")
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
