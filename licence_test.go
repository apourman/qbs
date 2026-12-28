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
	if out, err := exec.Command("go", "build", "-o", binary, "./qbs/cmd/qbs").CombinedOutput(); err != nil {
		t.Fatalf("build qbs: %v\n%s", err, out)
	}
	home := t.TempDir()
	sync := exec.Command(binary, "sync")
	sync.Dir = home
	sync.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "QBS_HOME=", "QBS_SKILL_TARGETS=", "CODEX_HOME=")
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
