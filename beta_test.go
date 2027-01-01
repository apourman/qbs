package qbs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// betaScript runs a script of tools/ in repo, with the programs in bin before all others.
func betaScript(t *testing.T, repo, bin, script string, args ...string) (string, error) {
	t.Helper()
	at, err := filepath.Abs(filepath.Join("tools", script))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", append([]string{filepath.ToSlash(at)}, args...)...)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// betaRepo returns a repository with the release 0.76.0, and git to run in it.
func betaRepo(t *testing.T) (repo string, git func(...string) string) {
	t.Helper()
	repo = t.TempDir()
	git = func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "beta")
	writeBeta(t, filepath.Join(repo, "VERSION"), "0.76.0\n")
	git("add", "VERSION")
	git("commit", "-q", "-m", "feat: what 0.76.0 brought")
	git("tag", "v0.76.0")
	return repo, git
}

func writeBeta(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// A beta is named for the release that comes after it, which release-please names later.
func TestABetaIsNamedForTheReleaseAfterIt(t *testing.T) {
	repo, git := betaRepo(t)
	for _, c := range []struct{ commit, tag, want string }{
		{"fix: one thing", "", "0.76.1-beta.1"},
		{"docs: a word on feat: and fix:", "v0.76.1-beta.1", "0.76.1-beta.2"},
		{"feat(app): another (#12)", "", "0.77.0-beta.1"},
		{"fix: a third", "v0.77.0-beta.9", "0.77.0-beta.10"},
		{"fix: a fourth", "v0.77.0-beta.10", "0.77.0-beta.11"},
	} {
		if git("commit", "-q", "--allow-empty", "-m", c.commit); c.tag != "" {
			git("tag", c.tag)
		}
		if got, err := betaScript(t, repo, t.TempDir(), "beta-version.sh"); err != nil || got != c.want {
			t.Errorf("after %q the beta is %q, %v, want %s", c.commit, got, err, c.want)
		}
	}

	repo, git = betaRepo(t)
	git("commit", "-q", "--allow-empty", "-m", "fix(cli)!: a command that is gone")
	if got, err := betaScript(t, repo, t.TempDir(), "beta-version.sh"); err != nil || got != "0.77.0-beta.1" {
		t.Errorf("after a breaking fix the beta is %q, %v", got, err)
	}
	git("tag", "-d", "v0.76.0")
	if got, err := betaScript(t, repo, t.TempDir(), "beta-version.sh"); err == nil {
		t.Errorf("without the last release's tag the beta is %q", got)
	}
}

// What is published is what the workflow built from the commit that beta is at, whole, and
// marked as a pre-release, which qbs update never offers.
func TestABetaIsPublishedAsAPreRelease(t *testing.T) {
	repo, git := betaRepo(t)
	git("remote", "add", "origin", repo)
	head := git("rev-parse", "HEAD")
	notes := filepath.Join(repo, "notes.md")
	writeBeta(t, notes, "what to try\n")

	// This gh has one run of the workflow, and writes down what it is asked to publish.
	bin := t.TempDir()
	said := filepath.ToSlash(filepath.Join(bin, "said"))
	writeBeta(t, filepath.Join(bin, "gh"), `#!/bin/sh
case "$1 $2" in
'run list') case "$*" in *"--commit $BUILT "*) echo 7 ;; esac ;;
'run download') mkdir "$5/beta-0.77.0-beta.1" && cd "$5/beta-0.77.0-beta.1" && printf qbs > qbs.tar.gz && sha256sum qbs.tar.gz > SHA256SUMS && printf "$SPOILED" >> qbs.tar.gz ;;
'release create') echo "$*" > '`+said+`' ;;
esac
`)
	t.Setenv("SPOILED", "")
	t.Setenv("BUILT", "another commit")
	if out, err := betaScript(t, repo, bin, "publish-beta.sh", filepath.ToSlash(notes)); err == nil {
		t.Errorf("a commit that no run built was published: %s", out)
	}
	t.Setenv("BUILT", head)
	t.Setenv("SPOILED", "x")
	if out, err := betaScript(t, repo, bin, "publish-beta.sh", filepath.ToSlash(notes)); err == nil {
		t.Errorf("a file that differs from its checksum was published: %s", out)
	}
	if _, err := os.Stat(said); err == nil {
		t.Fatal("gh was asked to publish one of them")
	}
	t.Setenv("SPOILED", "")
	if out, err := betaScript(t, repo, bin, "publish-beta.sh", filepath.ToSlash(notes)); err != nil {
		t.Fatalf("publish: %v\n%s", err, out)
	}
	asked, _ := os.ReadFile(said)
	for _, want := range []string{"release create v0.77.0-beta.1 ", " --target " + head + " ", " --prerelease ", "/qbs.tar.gz", "/SHA256SUMS"} {
		if !strings.Contains(string(asked), want) {
			t.Errorf("gh was asked for %q, without %q", asked, want)
		}
	}
}
