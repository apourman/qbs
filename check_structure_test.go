package qbs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestCheckStructureFlagsPackagesInReservedDirs runs the project-structure
// skill's root check on a repository holding an Ansible collection under
// infra/: it fails until the ADR records the collection's directory.
func TestCheckStructureFlagsPackagesInReservedDirs(t *testing.T) {
	script, err := filepath.Abs(".agents/skills/project-structure/check-structure.sh")
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func() error {
		cmd := exec.Command("sh", script)
		cmd.Dir = repo
		return cmd.Run()
	}
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	write("infra/ansible/galaxy.yml", "namespace: example\n")
	write("docs/adr/0001-project-structure.md", "`docs/` ADRs. `infra/` shared provisioning.\n")
	if check() == nil {
		t.Error("check passed with infra/ansible/galaxy.yml missing from the ADR")
	}
	write("docs/adr/0001-project-structure.md", "`docs/` ADRs. `infra/` shared provisioning. `infra/ansible/` stays a package here.\n")
	if err := check(); err != nil {
		t.Errorf("check failed with infra/ansible/ recorded: %v", err)
	}
}
