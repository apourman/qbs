package qbs

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const skillCheck = ".agents/skills/project-structure/check-structure.sh"

// checkRepo writes files into a fresh Git repository and runs the
// project-structure skill's root check there, returning its output and
// whether it passed.
func checkRepo(t *testing.T, files map[string]string) (string, bool) {
	t.Helper()
	script, err := filepath.Abs(skillCheck)
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	for name, body := range files {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", script)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// adr is a project-structure ADR recording app/ as a package and docs/ and
// tools/ as reserved directories, with the given structure block lines.
func adr(block ...string) string {
	return "`app/` the package. `docs/` ADRs. `tools/` scripts.\n\n```structure\npackage app/\n" +
		strings.Join(block, "\n") + "\n```\n"
}

// TestCheckStructureFlagsPackagesInReservedDirs runs the root check on a
// repository holding an Ansible collection under infra/: it fails until the
// ADR records the collection's directory.
func TestCheckStructureFlagsPackagesInReservedDirs(t *testing.T) {
	files := map[string]string{
		"infra/ansible/galaxy.yml":          "namespace: example\n",
		"docs/adr/0001-project-structure.md": "`docs/` ADRs. `infra/` shared provisioning.\n\n```structure\n```\n",
	}
	if out, ok := checkRepo(t, files); ok {
		t.Errorf("check passed with infra/ansible/galaxy.yml missing from the ADR:\n%s", out)
	}
	files["docs/adr/0001-project-structure.md"] = "`docs/` ADRs. `infra/` shared provisioning. `infra/ansible/` stays a package here.\n\n```structure\n```\n"
	if out, ok := checkRepo(t, files); !ok {
		t.Errorf("check failed with infra/ansible/ recorded:\n%s", out)
	}
}

// TestCheckStructurePlacement checks that every file sits in a feature's
// layer, a recorded non-package directory, or an allow line's path.
func TestCheckStructurePlacement(t *testing.T) {
	cases := []struct {
		name   string
		block  []string
		files  []string
		ok     bool
		listed []string // paths the failure must name
	}{
		{name: "file in a layer directory", files: []string{"app/orders/domain/order.go", "app/orders/data/sql/schema.sql"}, ok: true},
		{name: "one-file layer form", files: []string{"app/orders/domain.ts", "app/orders/domain.test.ts"}, ok: true},
		{name: "layer names in each language's spelling", files: []string{"app/Orders/UseCases/Place.cs", "app/orders/use_cases/place.py", "app/shared/Presentation.kt"}, ok: true},
		{name: "file directly in a feature", files: []string{"app/orders/helpers.ts", "app/orders/helpers/format.ts"}, listed: []string{"app/orders/helpers.ts", "app/orders/helpers/format.ts"}},
		{name: "file directly in a package", files: []string{"app/main.ts"}, listed: []string{"app/main.ts"}},
		{name: "allowed file directly in a package", block: []string{"allow app/main.ts composition root"}, files: []string{"app/main.ts"}, ok: true},
		{name: "root file", files: []string{"Makefile"}, listed: []string{"Makefile"}},
		{name: "allowed root file", block: []string{"# root build", "", "allow Makefile the build and test commands"}, files: []string{"Makefile"}, ok: true},
		{name: "file in a recorded non-package directory", files: []string{"tools/release.sh", "docs/guide.md"}, ok: true},
		{name: "star stays in one segment", block: []string{"allow app/*.ts loose package files"}, files: []string{"app/main.ts", "app/orders/helpers.ts"}, listed: []string{"app/orders/helpers.ts"}},
		{name: "double star spans segments", block: []string{"allow **/README.md docs", "allow app/cmd/** composition root"}, files: []string{"README.md", "app/orders/README.md", "app/cmd/app/main.go"}, ok: true},
		{name: "allow line without a reason", block: []string{"allow Makefile"}, files: []string{"Makefile"}, listed: []string{"allow Makefile"}},
		{name: "unknown block line", block: []string{"bogus app/ reason"}, listed: []string{"bogus app/ reason"}},
		{name: "hidden and ignored paths", files: []string{".github/workflows/ci.yml", "app/orders/.eslintrc", ".gitignore", "app/dist/bundle.js"}, ok: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"docs/adr/0001-project-structure.md": adr(c.block...)}
			for _, f := range c.files {
				files[f] = "x\n"
			}
			if _, ok := files[".gitignore"]; ok {
				files[".gitignore"] = "dist/\n"
			}
			out, ok := checkRepo(t, files)
			if ok != c.ok {
				t.Fatalf("passed = %v, want %v:\n%s", ok, c.ok, out)
			}
			for _, p := range c.listed {
				if !strings.Contains(out, p) {
					t.Errorf("output does not name %q:\n%s", p, out)
				}
			}
		})
	}
}

func TestCheckStructureNeedsABlock(t *testing.T) {
	out, ok := checkRepo(t, map[string]string{"docs/adr/0001-project-structure.md": "`docs/` ADRs.\n"})
	if ok || !strings.Contains(out, "project-structure") {
		t.Errorf("check without a structure block: passed = %v, want a failure naming the project-structure skill:\n%s", ok, out)
	}
}

// TestCheckStructureCopiesMatch keeps the repository's root check identical to
// the copy the project-structure skill installs.
func TestCheckStructureCopiesMatch(t *testing.T) {
	skill, err := os.ReadFile(skillCheck)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := os.ReadFile("tools/check-structure.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(skill, repo) {
		t.Error("tools/check-structure.sh differs from " + skillCheck + "; copy the skill's script over it")
	}
}
