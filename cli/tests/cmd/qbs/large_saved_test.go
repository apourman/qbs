package qbs_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// pointsAt is what Git LFS has in the history for a large file with text, and named what it calls that.
func pointsAt(text string) string {
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", named(text), len(text))
}
func named(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

// keepLarge has the project in dir keep the large file with text as Git LFS does.
func keepLarge(t *testing.T, dir, text string) {
	t.Helper()
	at := filepath.Join(dir, ".git", "lfs", "objects", named(text)[:2], named(text)[2:4], named(text))
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o444); err != nil {
		t.Fatal(err)
	}
}

// fleet is a project with two large files, of which this computer has one.
func (c *computer) fleet() (dir string) {
	c.T.Helper()
	dir = c.Path("repos", "fleet")
	machine.Git(c.T, c.Home, "init", "-q", "-b", "main", dir)
	c.put("repos/fleet/.gitattributes", "*.png filter=lfs diff=lfs merge=lfs -text\n")
	c.put("repos/fleet/ship.png", pointsAt("a ship"))
	c.put("repos/fleet/far.png", pointsAt("far away"))
	c.put("repos/fleet/.backlog/items/001-crane.md", "---\ntitle: Paint a crane\nstatus: open\n---\n")
	keepLarge(c.T, dir, "a ship")
	machine.Git(c.T, dir, "add", ".gitattributes", "ship.png", "far.png")
	machine.Git(c.T, dir, "commit", "-qm", "Two ships")
	return dir
}

// Forgejo gets the large files too, and qbs never says that a project is saved while one is not there.
func TestAProjectIsSavedWithItsLargeFiles(t *testing.T) {
	c := newComputer(t)
	dir := c.fleet()
	var out bytes.Buffer
	if err := runQbs(dir, []string{"save"}, nil, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(c.Forge, "large", "fleet", named("a ship"))); err != nil || string(got) != "a ship" {
		t.Errorf("Forgejo has %q, %v", got, err)
	}
	if said := out.String(); strings.HasPrefix(said, "Saved in Forgejo") || !strings.Contains(said, "1 large file is not in Forgejo") {
		t.Errorf("with a large file missing it says:\n%s", said)
	}
	if said := machine.Request(c.Page, "GET", "http://localhost/api/copies/fleet", "").Body.String(); !strings.Contains(said, "1 large file is not in Forgejo") {
		t.Errorf("the project's page gets %s", said)
	}
}
