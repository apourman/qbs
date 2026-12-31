package machine

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Git runs git in dir and returns what it says. The folders of tests are deeper than Git
// goes on Windows unless told to.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "core.longpaths=true"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// Projects writes files, by path, into a new folder of projects.
func Projects(t *testing.T, files map[string]string) string {
	t.Helper()
	folder := t.TempDir()
	for name, content := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

// Request asks h as a page of qbs does.
func Request(h http.Handler, method, url, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("content-type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

// Program puts a program called name in bin that writes its arguments, and those
// environment variables named in show, to a file, and then runs does. It returns
// that file.
func Program(t *testing.T, bin, name, show, does string) string {
	t.Helper()
	log := filepath.Join(bin, name+".log")
	// It takes a moment to start, as programs do.
	script := "#!/bin/sh\nsleep 0.2\n{ printf '%s\\n' \"$@\"; for v in " + show + "; do eval \"echo $v=\\$$v\"; done; } >>'" + log + "'\n" + does + "\n"
	Script(t, filepath.Join(bin, name), script)
	return log
}

// Eventually waits for a file to hold n lines, since programs start on their own. On a busy
// computer that takes many times longer than on an idle one, so it gives up only after a minute.
func Eventually(t *testing.T, path string, n int) string {
	t.Helper()
	for began := time.Now(); time.Since(began) < time.Minute; time.Sleep(10 * time.Millisecond) {
		if data, _ := os.ReadFile(path); bytes.Count(data, []byte("\n")) >= n {
			return string(data)
		}
	}
	data, _ := os.ReadFile(path)
	t.Fatalf("%s has %q, want %d lines", path, data, n)
	return ""
}
