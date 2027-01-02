package qbs

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const readmeCheck = ".agents/skills/update-readmes/check-readmes.sh"

// checkReadmes writes files into a fresh Git repository and runs the
// update-readmes skill's check there, returning its output and whether it
// passed.
func checkReadmes(t *testing.T, files map[string]string) (string, bool) {
	t.Helper()
	script, err := filepath.Abs(readmeCheck)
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

func TestCheckReadmesPassesAStandardReadme(t *testing.T) {
	files := map[string]string{
		"README.md":     "# App\n\nWhat it is.\n\n## Modules\n\n| Module | For |\n| --- | --- |\n| [`api/`](api/) | The API. |\n\nSee [Use](#use) and [the API](api/../api/README.md).\n\n## Use\n\nRun it.\n",
		"api/README.md": "# API\n",
	}
	if out, ok := checkReadmes(t, files); !ok {
		t.Errorf("a README within the standard failed:\n%s", out)
	}
}

func TestCheckReadmesFlagsEachBreak(t *testing.T) {
	long := strings.Repeat("word ", 400)
	tour := "`a.go` `b.go` `c.go` `d.go` `e.go` `f.go`\n"
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"long section":   {map[string]string{"README.md": "# T\n\n## Code\n\n" + long + "\n"}, "words (limit 350)"},
		"long readme":    {map[string]string{"README.md": "# T\n\n" + strings.Repeat("## S\n\n"+strings.Repeat("word ", 300)+"\n\n", 5)}, "limit 1200"},
		"file tour":      {map[string]string{"README.md": "# T\n\n## Code\n\n" + tour}, "source files"},
		"ignored link":   {map[string]string{"README.md": "# T\n\nSee [spec](.specs/x/spec.md).\n"}, "Git-ignored"},
		"link outside":   {map[string]string{"api/README.md": "# T\n\nSee [spec](x/../../../notes/spec.md).\n"}, "links out of the repository"},
		"backlog number": {map[string]string{"README.md": "# T\n\nFixed in Backlog 42.\n"}, "backlog item"},
		"unlinked cell":  {map[string]string{"README.md": "# T\n\n| File | For |\n| --- | --- |\n| `host.rs` | Host. |\n", "host.rs": ""}, "not linked"},
		"broken link":    {map[string]string{"README.md": "# T\n\nSee [x](missing.md).\n"}, "missing missing.md"},
		"injected link":  {map[string]string{"README.md": "# T\n\nSee [x](a`touch${IFS}PWNED`.md).\n"}, "links to missing"},
		"broken anchor":  {map[string]string{"README.md": "# T\n\nSee [x](#nowhere).\n"}, "missing anchor #nowhere"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if out, ok := checkReadmes(t, c.files); ok || !strings.Contains(out, c.want) {
				t.Errorf("want failure containing %q, got ok=%v:\n%s", c.want, ok, out)
			}
		})
	}
}

func TestCheckReadmesAllowsUnlinkedRuntimeFiles(t *testing.T) {
	files := map[string]string{"README.md": "# T\n\n| File | For |\n| --- | --- |\n| `app.log` | Written at run time. |\n"}
	if out, ok := checkReadmes(t, files); !ok {
		t.Errorf("a table naming a file absent from a fresh clone failed:\n%s", out)
	}
}

// Some Windows editors start a file with a byte order mark and end its lines
// with CRLF.
func TestCheckReadmesReadsWindowsFiles(t *testing.T) {
	files := map[string]string{
		"README.md": "\ufeff# Guide\r\n\r\n[Top](#guide), [more](OTHER.md#more).\r\n\r\n" + strings.Repeat("word\r\n\r\n", 200),
		"OTHER.md":  "\ufeff# More\r\n",
	}
	if out, ok := checkReadmes(t, files); !ok {
		t.Errorf("a README within the standard failed:\n%s", out)
	}
	fenced := map[string]string{"README.md": "\ufeff```sh\r\nx\r\n```\r\n\r\n[x](missing.md)\r\n"}
	if out, ok := checkReadmes(t, fenced); ok || !strings.Contains(out, "missing missing.md") {
		t.Errorf("want the link after a code block on line 1 checked, got ok=%v:\n%s", ok, out)
	}
}

func TestCheckReadmesCopiesMatch(t *testing.T) {
	skill, err := os.ReadFile(readmeCheck)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := os.ReadFile("tools/check-readmes.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(skill, repo) {
		t.Error("tools/check-readmes.sh differs from " + readmeCheck + "; copy the skill's script over it")
	}
}
