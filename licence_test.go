package qbs_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// MIT asks for its notice in every copy, so each skill folder taken from
// someone else carries its author's LICENSE wherever qbs copies it.
func TestBorrowedSkillsKeepTheirAuthorsLicence(t *testing.T) {
	borrowed := map[string][]string{
		"Copyright (c) 2026 Matt Pocock": {
			"code-review", "codebase-design", "diagnosing-bugs", "domain-modeling",
			"grilling", "handoff", "improve-codebase-architecture", "prototype",
			"research", "resolving-merge-conflicts", "tdd", "to-spec",
			"to-tickets", "triage", "wizard", "writing-for-agents",
		},
		"Copyright (c) 2026 DietrichGebert": {"ponytail", "ponytail-debt", "ponytail-review"},
	}
	notices, err := os.ReadFile("THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatal(err)
	}
	catalog := qbs.BuiltinSkills()
	want := map[string][]byte{}
	for copyright, names := range borrowed {
		for _, name := range names {
			licence, err := fs.ReadFile(catalog, path.Join(name, "LICENSE"))
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			if !strings.Contains(string(licence), copyright) {
				t.Errorf("%s/LICENSE does not say %q", name, copyright)
			}
			if !strings.Contains(string(notices), "`"+name+"`") {
				t.Errorf("THIRD_PARTY_NOTICES.md does not name %s", name)
			}
			want[name] = licence
		}
	}
	// A folder that gains a LICENSE is borrowed, so it belongs above and in
	// the notices.
	found, err := fs.Glob(catalog, "*/LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range found {
		if _, listed := want[path.Dir(file)]; !listed {
			t.Errorf("%s is not listed as borrowed", file)
		}
	}

	binary := filepath.Join(t.TempDir(), "qbs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, "./cli/cmd/qbs").CombinedOutput(); err != nil {
		t.Fatalf("build qbs: %v\n%s", err, out)
	}
	home := t.TempDir()
	sync := exec.Command(binary, "sync")
	sync.Dir = home
	sync.Env = append(append(os.Environ(), machine.HomeEnv(home)...), "QBS_HOME=", "QBS_SKILL_TARGETS=", "CODEX_HOME=")
	if out, err := sync.CombinedOutput(); err != nil {
		t.Fatalf("qbs sync: %v\n%s", err, out)
	}
	for _, target := range []string{".qbs/skills", ".agents/skills", ".claude/skills", ".config/opencode/skills"} {
		for name, licence := range want {
			got, err := os.ReadFile(filepath.Join(home, target, name, "LICENSE"))
			if err != nil || string(got) != string(licence) {
				t.Errorf("qbs sync did not copy %s/LICENSE to %s: %v", name, target, err)
			}
		}
	}
}

// The releases hold qbs and its Windows window, so the notices give the licence of every
// module built into either, and of the code a module carries with a licence of its own. Code
// copied with only a comment to say so is not found here: read a new version of a module for it
// before naming that version in the notices.
func TestNoticesHoldTheLicencesOfEveryModule(t *testing.T) {
	file, err := os.ReadFile("THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatal(err)
	}
	words := func(text []byte) string { return strings.Join(strings.Fields(string(text)), " ") }
	notices := words(file)
	seen := map[string]bool{}
	for _, build := range []struct{ module, program, system string }{
		{".", "./cli/cmd/qbs", "linux"},
		{".", "./cli/cmd/qbs", "windows"},
		{".", "./cli/cmd/qbs", "darwin"},
		{"app/windows", "./cmd/qbs-window", "windows"},
	} {
		for _, arch := range []string{"amd64", "arm64"} {
			list := exec.Command("go", "list", "-tags", "production", "-deps", "-f",
				"{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}\t{{end}}{{end}}{{.Dir}}", build.program)
			list.Dir = build.module
			list.Env = append(os.Environ(), "GOOS="+build.system, "GOARCH="+arch, "CGO_ENABLED=0")
			out, err := list.Output()
			if err != nil {
				t.Fatalf("list what %s is built from: %v", build.program, err)
			}
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				fields := strings.Split(line, "\t")
				if len(fields) != 3 { // the standard library, and the window's own packages
					continue
				}
				module, root, dir := fields[0], fields[1], fields[2]
				if !seen[module] && !strings.Contains(notices, module) {
					t.Errorf("THIRD_PARTY_NOTICES.md does not name %s", module)
				}
				seen[module] = true
				for ; !seen[dir] && strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
					seen[dir] = true
					entries, err := os.ReadDir(dir)
					if err != nil {
						t.Fatal(err)
					}
					for _, entry := range entries {
						name := strings.ToUpper(entry.Name())
						if entry.IsDir() || !strings.HasPrefix(name, "LICENSE") && !strings.HasPrefix(name, "NOTICE") && !strings.HasPrefix(name, "COPYING") {
							continue
						}
						licence, err := os.ReadFile(filepath.Join(dir, entry.Name()))
						if err != nil {
							t.Fatal(err)
						}
						if !strings.Contains(notices, words(licence)) {
							t.Errorf("THIRD_PARTY_NOTICES.md does not hold %s of %s", strings.TrimPrefix(filepath.Join(dir, entry.Name()), root), module)
						}
					}
				}
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("no module was found, so nothing was checked")
	}
}
