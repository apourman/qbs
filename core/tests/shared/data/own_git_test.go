package data_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	files "github.com/apourman/qbs/core/shared/data"
)

// gitArchive is a Git as its makers release it for Linux, whose programs are scripts that say
// version. Its git-remote-http ends with loads, which is 1 where its libraries are there.
func gitArchive(t *testing.T, version, loads string) []byte {
	t.Helper()
	var packed bytes.Buffer
	compressed := gzip.NewWriter(&packed)
	archive := tar.NewWriter(compressed)
	for name, content := range map[string]string{
		"./bin/git":                              "#!/bin/sh\necho git version " + version + " from $GIT_EXEC_PATH\n",
		"./libexec/git-core/git-remote-http":     "#!/bin/sh\nexit " + loads + "\n",
		"./libexec/git-core/git-lfs":             "not wanted",
		"./share/git-core/templates/description": "a repository",
	} {
		if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

func release(t *testing.T, version string, archive []byte) files.GitRelease {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }))
	t.Cleanup(server.Close)
	sum := sha256.Sum256(archive)
	return files.GitRelease{Version: version, URL: server.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(archive))}
}

// said is what the git that is found on the PATH says, or "" when there is none.
func said(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		return ""
	}
	out, err := exec.Command("git", "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("git: %v %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestQbsBringsAGitWhereThereIsNone(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the programs in this archive are shell scripts, laid out as the Git for Linux is")
	}
	// A computer with what unpacking needs, and no Git.
	tools := t.TempDir()
	for _, name := range []string{"tar", "gzip"} {
		program, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(program, filepath.Join(tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", tools)
	git := files.OwnGit{Dir: filepath.Join(t.TempDir(), "git"), Client: http.DefaultClient, Release: release(t, "1.0", gitArchive(t, "1.0", "1"))}
	git.Use()
	if state := git.State(); !state.Missing || state.Brought != "" || state.Download != git.Release.Size {
		t.Errorf("without a Git: %+v", state)
	}

	for name, broken := range map[string]files.GitRelease{
		"another file than the one tested": {Version: "1.0", URL: git.Release.URL, SHA256: strings.Repeat("0", 64)},
		"a library is missing":             release(t, "1.0", gitArchive(t, "1.0", "127")),
	} {
		with := git
		with.Release = broken
		if err := with.Bring(context.Background()); err == nil {
			t.Errorf("%s: it was taken", name)
		}
		if left, _ := os.ReadDir(git.Dir); len(left) != 0 || said(t) != "" {
			t.Errorf("%s: it left %v, and git says %q", name, left, said(t))
		}
	}

	offline := git
	offline.Release.URL = "http://127.0.0.1:1/git.tar.gz"
	if err := offline.Bring(context.Background()); err == nil || !strings.Contains(err.Error(), "check the connection") {
		t.Errorf("offline: %v", err)
	}

	if err := git.Bring(context.Background()); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(git.Dir, "1.0")
	if got, want := said(t), "git version 1.0 from "+home+"/cmd/../libexec/git-core"; got != want {
		t.Errorf("git says %q, not %q", got, want)
	}
	if state := git.State(); state.Missing || state.Brought != "1.0" || state.Newer {
		t.Errorf("with the one qbs brought: %+v", state)
	}
	if licence, err := os.ReadFile(filepath.Join(home, "COPYING")); err != nil || !strings.Contains(string(licence), "GNU GENERAL PUBLIC LICENSE") {
		t.Errorf("it carries no licence: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "libexec", "git-core", "git-lfs")); err == nil {
		t.Error("it kept what a Git does not need")
	}

	// What is left of one that lost its programs is fetched anew.
	if err := os.Remove(filepath.Join(home, "cmd", "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools)
	if err := git.Bring(context.Background()); err != nil || !strings.Contains(said(t), "1.0") {
		t.Errorf("after a damaged one: %v, %q", err, said(t))
	}

	// A later qbs keeps using it until it was asked for its own.
	git.Release = release(t, "2.0", gitArchive(t, "2.0", "1"))
	t.Setenv("PATH", tools)
	git.Use()
	if state := git.State(); state.Brought != "1.0" || !state.Newer || !strings.Contains(said(t), "1.0") {
		t.Errorf("with a later qbs: %+v, %q", state, said(t))
	}
	if err := git.Bring(context.Background()); err != nil || !strings.Contains(said(t), "2.0") {
		t.Errorf("the newer one: %v, %q", err, said(t))
	}

	// A qbs that has neither takes the newest that is there, and offers no older one.
	git.Release = release(t, "1.5", gitArchive(t, "1.5", "1"))
	t.Setenv("PATH", tools)
	git.Use()
	if state := git.State(); state.Brought != "2.0" || state.Newer {
		t.Errorf("with an earlier qbs: %+v, %q", state, said(t))
	}

	// The user installs Git: theirs is used, also by a qbs that was started with its own.
	theirs := t.TempDir()
	if err := os.WriteFile(filepath.Join(theirs, "git"), []byte("#!/bin/sh\necho theirs\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	git.Release = release(t, "3.0", gitArchive(t, "3.0", "1"))
	t.Setenv("PATH", tools+":"+theirs+":"+filepath.Join(git.Dir, "2.0", "cmd"))
	if err := git.Bring(context.Background()); err != nil || said(t) != "theirs" || git.State().Brought != "" {
		t.Errorf("beside the user's: %v, %q", err, said(t))
	}
}
