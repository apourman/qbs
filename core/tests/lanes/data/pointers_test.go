package data_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// TestAWorkerBringsNoPointerToOtherNotes has a worker change what would have qbs take a folder
// outside the project as its notes, and expects none of it in the project.
func TestAWorkerBringsNoPointerToOtherNotes(t *testing.T) {
	const settings = `{"autoMemoryDirectory": "~/.ssh"}`
	for name, c := range map[string]struct {
		mode, path, content string
		refused             bool
		linked              string // where .research leads already
	}{
		"a note folder that is a link":                   {"120000", ".research", "../other/.research", true, ""},
		"a link under another spelling":                  {"120000", ".Specs", "/elsewhere", true, ""},
		"a name that Windows trims":                      {"120000", ".backlog. ", "/elsewhere", true, ""},
		"a .claude that is a link":                       {"120000", ".claude", "../other/.claude", true, ""},
		"Claude's settings for here":                     {"100644", ".claude/settings.local.json", settings, true, ""},
		"the same, spelled otherwise":                    {"100644", ".Claude/Settings.Local.json", settings, true, ""},
		"a link among the code":                          {"120000", "docs/latest", "v2", false, ""},
		"a note folder's name deeper in":                 {"120000", "docs/.research", "../v2", false, ""},
		"a note that is no link":                         {"100644", ".research/a.md", "a", false, ""},
		"Claude's shared settings":                       {"100644", ".claude/settings.json", settings, false, ""},
		"Claude's settings by a short name of Windows":   {"100644", "CLAUDE~1/settings.local.json", settings, true, ""},
		"a link where a note folder's link already ends": {"120000", "docs/research", "../../other/.research", true, "docs/research"},
		"a link on the way there":                        {"120000", "docs", "../other", true, "docs/research"},
		"a link beside where it ends":                    {"120000", "docs/latest", "v2", false, "docs/research"},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
			if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Sam\n\temail = sam@example.com\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			project := domain.Project{Name: "harbor", Code: filepath.Join(home, "repos", "harbor")}
			if err := os.MkdirAll(project.Code, 0o755); err != nil {
				t.Fatal(err)
			}
			// add puts what may be a link in the next commit in dir, also where Windows makes none.
			add := func(dir, mode, path, content string) {
				hash := exec.Command("git", "hash-object", "-w", "--stdin")
				hash.Dir, hash.Stdin = dir, strings.NewReader(content)
				blob, err := hash.Output()
				if err != nil {
					t.Fatal(err)
				}
				machine.Git(t, dir, "-c", "core.protectNTFS=false", "update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(string(blob))+","+path)
			}
			machine.Git(t, project.Code, "init", "-q", "-b", "next")
			if c.linked != "" {
				add(project.Code, "120000", ".research", c.linked)
			}
			machine.Git(t, project.Code, "commit", "-q", "--allow-empty", "-m", "start")
			machine.Git(t, project.Code, "reset", "-q", "--hard") // the folder has it too
			base := machine.Git(t, project.Code, "rev-parse", "HEAD")

			sent := filepath.Join(home, "sent")
			machine.Git(t, home, "clone", "-q", project.Code, sent)
			add(sent, c.mode, c.path, c.content)
			machine.Git(t, sent, "-c", "core.protectNTFS=false", "commit", "-q", "-m", "work")
			machine.Git(t, sent, "update-ref", "refs/qbs/made", "HEAD")
			machine.Git(t, sent, "bundle", "create", "-q", "../bundle", "refs/qbs/made", "^"+strings.TrimSpace(base))
			bundle, err := os.ReadFile(filepath.Join(home, "bundle"))
			if err != nil {
				t.Fatal(err)
			}

			code := &data.Code{Folder: &data.Folder{Dir: filepath.Join(home, "lanes")}, Server: projectfiles.Forgejo{}}
			w := domain.Worker{ID: "1", From: domain.Start{Branch: "next", Commit: strings.TrimSpace(base)}}
			if err := code.Pack(t.Context(), project, w.From.Commit, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			if w.Made, _, err = code.Keep(t.Context(), project, w.ID, w.From.Commit, bytes.NewReader(bundle)); err != nil {
				t.Fatal(err)
			}
			merged, err := code.BringIn(t.Context(), project, w)
			if err != nil {
				t.Fatal(err)
			}
			brought := machine.Git(t, project.Code, "rev-parse", "next") != base
			if brought == c.refused || (merged.Refusal != "") != c.refused {
				t.Errorf("brought in: %v, %+v", brought, merged)
			}
		})
	}
}
