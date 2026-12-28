package tests_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	shared "github.com/apourman/qbs/qbs/shared/data"
)

// TestChecksReadWindowsFiles runs the shell checks, qbs's own and the ones its
// skills ship, on Markdown with a byte order mark or CRLF line endings.
func TestChecksReadWindowsFiles(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		script, skill string
		files         map[string]string
	}{
		{"check-structure.sh", "project-structure", map[string]string{
			"docs/adr/0001-project-structure.md": "# Layout\r\n\r\n`app/` and `docs/`.\r\n\r\n```structure\r\npackage app/\r\n```\r\n",
			"app/orders/domain/order.ts":         "",
		}},
		{"check-readmes.sh", "update-readmes", map[string]string{
			"README.md": "\ufeff# Guide\r\n\r\n[Top](#guide), [more](OTHER.md#more).\r\n",
			"OTHER.md":  "\ufeff# More\r\n",
		}},
	} {
		dir := t.TempDir()
		for name, content := range c.files {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run := func(name string, args ...string) ([]byte, error) {
			cmd := exec.Command(name, args...)
			cmd.Dir, cmd.Env = dir, shared.GitEnviron()
			return cmd.CombinedOutput()
		}
		if out, err := run("git", "init", "-q"); err != nil {
			t.Fatalf("git init: %s", out)
		}
		for _, script := range []string{"tools/" + c.script, ".agents/skills/" + c.skill + "/" + c.script} {
			if out, err := run("sh", filepath.Join(root, script)); err != nil {
				t.Errorf("%s: %v\n%s", script, err, out)
			}
		}
	}
}
