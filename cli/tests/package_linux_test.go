// Package tests_test tries what a release hands out.
package tests_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// newer is the release that comes out while the installed one runs.
const newer = "99.0.0"

// TestThePackage starts the download as a person does, opens what it installed, updates it
// with the page's button and removes it. It installs qbs for whoever runs it, so package.yml
// runs it in a container of its own on each distribution, over what GoReleaser built.
// QBS_PACKAGE is the folder with that download and with newer, a qbs of the release newer.
// QBS_WANT_COMMAND is what gives the right that the container lacks, if it lacks one.
func TestThePackage(t *testing.T) {
	built := os.Getenv("QBS_PACKAGE")
	if built == "" {
		t.Skip("it installs qbs for this user, so it runs in a container only (package.yml)")
	}
	downloads, err := filepath.Glob(filepath.Join(built, "qbs-setup_*_linux_"+runtime.GOARCH))
	if err != nil || len(downloads) != 1 {
		t.Fatalf("downloads: %q, %v", downloads, err)
	}
	version := strings.Split(filepath.Base(downloads[0]), "_")[1]
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	home, stubs := t.TempDir(), t.TempDir()
	machine.Home(t, home)
	opened := filepath.Join(stubs, "opened")
	// The desktop's way to open a page, which keeps the address for the test.
	machine.Script(t, filepath.Join(stubs, "xdg-open"), "#!/bin/sh\necho \"$1\" >>'"+opened+"'\n")
	t.Setenv("PATH", stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("DISPLAY", ":0")
	// GitHub is a stand-in, which the installed qbs takes for the real one.
	github := machine.Releases(t, version, map[string]string{})

	// A browser saves a download without the right to run it.
	download := filepath.Join(t.TempDir(), filepath.Base(downloads[0]))
	if err := os.WriteFile(download, read(downloads[0]), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) string {
		t.Helper()
		said, err := exec.Command(name, args...).CombinedOutput()
		t.Logf("$ %s %s\n%s", name, strings.Join(args, " "), said)
		if err != nil {
			t.Fatal(err)
		}
		return string(said)
	}
	run("chmod", "+x", download)
	program := filepath.Join(home, ".local", "bin", "qbs")
	t.Cleanup(func() {
		if _, err := os.Stat(program); err == nil {
			_ = exec.Command(program, "uninstall").Run()
		}
	})
	said := run(download)
	want := []string{"Installed qbs in " + filepath.Dir(program), "opens the projects in " + filepath.Join(home, "Projects"), "qbs is opening."}
	command := os.Getenv("QBS_WANT_COMMAND")
	for _, want := range append(want, command) {
		if !strings.Contains(said, want) {
			t.Errorf("setup said %q, want %q", said, want)
		}
	}
	share := filepath.Join(home, ".local", "share")
	entry, picture := filepath.Join(share, "applications", "qbs.desktop"), filepath.Join(share, "icons", "hicolor", "256x256", "apps", "qbs.png")
	licences := filepath.Join(share, "doc", "qbs")
	for _, file := range []string{program, entry, picture, filepath.Join(licences, "LICENSE"), filepath.Join(licences, "THIRD_PARTY_NOTICES.md")} {
		if _, err := os.Stat(file); err != nil {
			t.Error(err)
		}
	}
	if said := run(program, "--version"); said != "qbs "+version+"\n" {
		t.Errorf("qbs --version says %q, want %s", said, version)
	}

	// It opened by itself. The address lets one browser in, as this one.
	var address string
	if !machine.Until(func() bool {
		lines, _ := os.ReadFile(opened)
		address, _, _ = strings.Cut(string(lines), "\n")
		return address != ""
	}) {
		t.Fatal("nothing opened")
	}
	at, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, Transport: &http.Transport{DisableKeepAlives: true, Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { // qbs.localhost
			return (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:"+at.Port())
		}}}
	get := func(path string) string {
		req, err := http.NewRequest("GET", "http://"+at.Host+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept", "text/html,*/*") // as a browser asks for a page
		res, err := browser.Do(req)
		if err != nil {
			return err.Error()
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return string(body)
	}
	if page := get(at.RequestURI()); !strings.Contains(page, "<title>qbs</title>") {
		t.Fatalf("%s gave %q", address, page)
	}
	if command != "" {
		var shown struct{ Help struct{ Command string } }
		sandboxes := get("/api/sandboxes")
		if err := json.Unmarshal([]byte(sandboxes), &shown); err != nil || !strings.Contains(sandboxes, strings.ReplaceAll(command, `"`, `\"`)) {
			t.Errorf("the page says of sandboxes %s, want %s", sandboxes, command)
		}
	}

	// A release comes out, and the page's button installs it.
	archive := tarred(t, read(filepath.Join(built, "newer")))
	name := "qbs_" + newer + "_linux_" + runtime.GOARCH + ".tar.gz"
	files := map[string]string{name: archive, "SHA256SUMS": fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(archive)), name)}
	github.Version, github.Files = newer, files
	post := func(path, body string) string {
		t.Helper()
		res, err := browser.Post("http://"+at.Host+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		said, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", path, res.StatusCode, said)
		}
		return string(said)
	}
	post("/api/update-check", "{}")
	if state := get("/api/update"); !regexp.MustCompile(`"button": ?true`).MatchString(state) {
		t.Fatalf("the page offers no button: %s", state)
	}
	post("/api/update", `{"version":"`+newer+`"}`)
	// The page restarts qbs once the new one can take over, and comes back with what that
	// answered.
	var state string
	if !machine.Until(func() bool {
		state = get("/api/update")
		return strings.Contains(state, `"restart":"`+newer+`"`)
	}) {
		t.Fatalf("the update does not end: %s", state)
	}
	var restarted struct{ Ticket string }
	if err := json.Unmarshal([]byte(post("/api/restart", "{}")), &restarted); err != nil {
		t.Fatal(err)
	}
	var versions string
	if !machine.Until(func() bool {
		get("/?ticket=" + url.QueryEscape(restarted.Ticket))
		versions = get("/api/versions")
		return strings.Contains(versions, `"version":"`+newer+`"`)
	}) {
		t.Fatalf("the page does not come back updated: %s", versions)
	}
	if said := run(program, "--version"); said != "qbs "+newer+"\n" {
		t.Errorf("qbs --version says %q after the update", said)
	}

	mine := filepath.Join(home, "Projects", "mine.txt")
	if err := os.WriteFile(mine, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	said = run(program, "uninstall")
	for _, want := range []string{"Took qbs away", "Projects: " + filepath.Join(home, "Projects")} {
		if !strings.Contains(said, want) {
			t.Errorf("uninstall said %q, want %q", said, want)
		}
	}
	for _, gone := range []string{program, entry, picture, licences, filepath.Join(home, ".config", "qbs")} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s stays: %v", gone, err)
		}
	}
	if !machine.Until(func() bool {
		connection, err := net.Dial("tcp", "127.0.0.1:"+at.Port())
		if err == nil {
			connection.Close()
		}
		return err != nil
	}) {
		t.Error("qbs still runs")
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error(err)
	}
}

func tarred(t *testing.T, program []byte) string {
	t.Helper()
	var archive bytes.Buffer
	packed := gzip.NewWriter(&archive)
	files := tar.NewWriter(packed)
	if err := files.WriteHeader(&tar.Header{Name: "qbs", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(program))}); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Write(program); err != nil {
		t.Fatal(err)
	}
	if err := files.Close(); err != nil {
		t.Fatal(err)
	}
	if err := packed.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.String()
}
