package domain_test

import (
	"slices"
	"strings"
	"testing"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestWhatAWorkerLeavesForTheUser(t *testing.T) {
	changes := []lanes.Change{{Path: "a"}}
	for name, c := range map[string]struct {
		report   lanes.Report
		made     string
		diskFull bool
		waits    bool
		left     string
	}{
		"all of it was checked":              {lanes.Report{Checked: []string{"tests"}}, "abc", false, false, ""},
		"something was not":                  {lanes.Report{Left: []string{"on Windows"}}, "abc", false, true, "on Windows"},
		"a limit was met, and not mentioned": {lanes.Report{Limits: []string{"needs Windows"}}, "abc", false, true, "needs Windows"},
		"the project cannot be built":        {lanes.Report{Missing: ".NET Framework"}, "abc", false, true, ".NET Framework"},
		"no report":                          {lanes.NoReport(), "abc", false, true, "no report"},
		"the disk was full":                  {lanes.Report{Checked: []string{"tests"}}, "abc", true, true, "disk was full"},
		"nothing changed":                    {lanes.Report{Left: []string{"on Windows"}}, "", false, false, "on Windows"},
	} {
		w := lanes.Worker{State: lanes.Working}
		w.Finish(c.report, c.made, changes, c.diskFull)
		if w.WaitsForCheck() != c.waits || !strings.Contains(strings.Join(w.Report.Left, "\n"), c.left) || c.left == "" && len(w.Report.Left) != 0 {
			t.Errorf("%s: waits %v, left %q", name, w.WaitsForCheck(), w.Report.Left)
		}
		w.Brought.Commit = "def"
		if w.Done() == c.waits {
			t.Errorf("%s: once it is in the project, done is %v", name, w.Done())
		}
		if w.Checked = true; !w.Done() {
			t.Errorf("%s: it is not done after the user's check", name)
		}
	}
}

func TestALaneLearnsFromItsWorkers(t *testing.T) {
	var lane lanes.Lane
	lane.Learn(lanes.Report{Limits: []string{"the tray"}})
	lane.Learn(lanes.Report{Limits: []string{"the tray", "the sound"}})
	lane.Learn(lanes.Report{}) // one that did not come near them
	if !lane.Known || !slices.Equal(lane.Limits, []string{"the tray", "the sound"}) || lane.Refusal() != "" {
		t.Errorf("it knows %+v", lane)
	}
	if lane.Learn(lanes.Report{Missing: "Windows"}); lane.Refusal() == "" {
		t.Error("a project that cannot be built gets a worker")
	}
}

func TestWhatRunsInACheck(t *testing.T) {
	for path, runs := range map[string]bool{
		"main.go": false, "docs/latest.md": false, "contest.go": false, "src/Attest.cs": false, "README.md": false,
		"main_test.go": true, "tests/fixture.txt": true, "src/app.test.ts": true, "Core/OrderTests.cs": true, "conftest.py": true,
		"Makefile": true, "tools/build.ps1": true, "app/App.csproj": true, ".github/workflows/x.yml": true, ".husky/post-merge": true, "web/vite.config.ts": true, "package.json": true,
	} {
		if got := (lanes.Change{Path: path}).RunsInCheck(); got != runs {
			t.Errorf("%s: %v", path, got)
		}
	}
}

func TestSpaceForMore(t *testing.T) {
	for name, c := range map[string]struct {
		space        lanes.Space
		disk, memory int
	}{
		"enough of both":                 {lanes.Space{Disk: 32000, DiskFree: 20000, Memory: 3900, MemoryFree: 2000, MostMemory: 8}, 0, 0},
		"a disk that is nearly full":     {lanes.Space{Disk: 32000, DiskFree: 3000, Memory: 3900, MemoryFree: 2000, MostMemory: 8}, 48, 0},
		"a disk that may grow no more":   {lanes.Space{Disk: 512 << 10, DiskFree: 3000, Memory: 3900, MemoryFree: 2000, MostMemory: 8}, 0, 0},
		"little memory":                  {lanes.Space{Disk: 32000, DiskFree: 20000, Memory: 3900, MemoryFree: 200, MostMemory: 8}, 0, 6},
		"little memory, near its most":   {lanes.Space{Disk: 32000, DiskFree: 20000, Memory: 6900, MemoryFree: 200, MostMemory: 8}, 0, 8},
		"little memory, and all it gets": {lanes.Space{Disk: 32000, DiskFree: 20000, Memory: 7900, MemoryFree: 200, MostMemory: 8}, 0, 0},
	} {
		if disk, memory := c.space.WantsDisk(), c.space.WantsMemory(); disk != c.disk || memory != c.memory {
			t.Errorf("%s: %d GB of disk, %d of memory", name, disk, memory)
		}
	}
	if !(lanes.Space{DiskFree: 3}).Full() || (lanes.Space{DiskFree: 300}).Full() {
		t.Error("what is full is wrong")
	}
}

func TestEachProjectHasSandboxesOfItsOwn(t *testing.T) {
	one, other := lanes.Project{Name: "Héllo Wörld " + strings.Repeat("x", 80), Code: "/a/one"}, lanes.Project{Name: "Héllo Wörld " + strings.Repeat("x", 80), Code: "/b/one"}
	odd := lanes.Project{Name: "…", Code: "/c"}
	for _, project := range []lanes.Project{one, other, odd} {
		if refusal := (shared.Sandbox{Name: project.SandboxOf("Codex", 12)}).Refusal(); refusal != "" {
			t.Error(refusal)
		}
	}
	kept := map[string]bool{one.Sandbox(1): true, one.Sandbox(2): false, one.SandboxOf("Codex", 1): true, other.Sandbox(1): true, "qbs-forgejo": true}
	if its := one.Sandboxes(kept); !slices.Equal(its, []string{one.Sandbox(1), one.Sandbox(2), one.SandboxOf("Codex", 1)}) {
		t.Errorf("its sandboxes are %v", its)
	}
}
