package domain_test

import (
	"errors"
	"testing"
	"time"

	leftovers "github.com/apourman/qbs/core/leftovers/domain"
)

var now = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

// idle is a worktree that passes every rule.
func idle() leftovers.Folder {
	return leftovers.Folder{Name: "097-qbs-clean", Changed: now.Add(-73 * time.Hour), OnBranch: true}
}

func TestIdleCleanWorktreeMayGo(t *testing.T) {
	for _, name := range []string{"097-qbs-clean", "agent-ac618a8b8f20333dd", "readme-sweep", "abcdef", "x-12345", "x-1234567"} {
		folder := idle()
		folder.Name = name
		if reason := folder.Keep(now); reason != "" {
			t.Errorf("%s is kept: %s", name, reason)
		}
	}
}

func TestReasonsToKeepEverything(t *testing.T) {
	cases := map[string]struct {
		change func(*leftovers.Folder)
		want   string
	}{
		"changed within 3 days": {func(f *leftovers.Folder) { f.Changed = now.Add(-71 * time.Hour) }, "changed within 3 days"},
		"changed in the future": {func(f *leftovers.Folder) { f.Changed = now.Add(time.Hour) }, "changed within 3 days"},
		"running process":       {func(f *leftovers.Folder) { f.InUse = true }, "a running process works in it"},
		"outside":               {func(f *leftovers.Folder) { f.Outside = true }, "outside the repository's folder"},
		"moved":                 {func(f *leftovers.Folder) { f.Moved = true }, "Git lists it at another path: run git worktree repair"},
		"unread":                {func(f *leftovers.Folder) { f.Unread = "permission denied" }, "could not be checked: permission denied"},
		"in a busy temp folder": {func(f *leftovers.Folder) { f.Held = "changed within 3 days" }, "its session's temp folder stays: changed within 3 days"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			for _, unlisted := range []bool{false, true} {
				folder := idle()
				folder.Unlisted = unlisted
				test.change(&folder)
				if got := folder.KeepAll(now); got != test.want {
					t.Errorf("build output: got %q, want %q", got, test.want)
				}
				if got := folder.Keep(now); got != test.want {
					t.Errorf("folder: got %q, want %q", got, test.want)
				}
			}
		})
	}
}

func TestReasonsToKeepWorktreeButNotItsBuildOutput(t *testing.T) {
	cases := map[string]struct {
		change func(*leftovers.Folder)
		want   string
	}{
		"uncommitted or untracked": {func(f *leftovers.Folder) { f.Uncommitted = "a.rs" }, "uncommitted or untracked file: a.rs"},
		"commit on no branch":      {func(f *leftovers.Folder) { f.OnBranch = false }, "its commit is on no branch"},
		"unique ignored file":      {func(f *leftovers.Folder) { f.Unique = ".env" }, "ignored file unlike the primary checkout's: .env"},
		"locked":                   {func(f *leftovers.Folder) { f.Locked = true }, "locked"},
		"app-made name":            {func(f *leftovers.Folder) { f.Name = "ecstatic-elgamal-d1be56" }, "made by the Claude app: archive its session"},
		"operation under way":      {func(f *leftovers.Folder) { f.UnderWay = "rebase" }, "a rebase is under way"},
		"nested repository":        {func(f *leftovers.Folder) { f.Nested = "vendor/x" }, "holds another Git repository: vendor/x"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			folder := idle()
			test.change(&folder)
			if got := folder.Keep(now); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
			if got := folder.KeepAll(now); got != "" {
				t.Errorf("build output is kept: %s", got)
			}
		})
	}
}

func TestUnlistedFolderGoesOnlyWhenNothingElseIsInIt(t *testing.T) {
	folder := leftovers.Folder{Name: "old", Unlisted: true, Changed: now.Add(-73 * time.Hour)}
	if reason := folder.Keep(now); reason != "" {
		t.Errorf("empty folder is kept: %s", reason)
	}
	folder.SeeUnlisted(".git")
	if folder.Unique != "" {
		t.Errorf("the .git pointer counts as a file: %q", folder.Unique)
	}
	folder.SeeUnlisted("notes.md")
	folder.SeeUnlisted("other.md")
	if got, want := folder.Keep(now), "Git no longer lists it, and it holds other files: notes.md"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestIdleSessionFolderGoesUnlessItHoldsAWorktreeThatStays(t *testing.T) {
	cases := map[string]struct {
		change func(*leftovers.Folder)
		want   string
	}{
		"idle":                  {func(*leftovers.Folder) {}, ""},
		"changed within 3 days": {func(f *leftovers.Folder) { f.Changed = now.Add(-71 * time.Hour) }, "changed within 3 days"},
		"running process":       {func(f *leftovers.Folder) { f.InUse = true }, "a running process works in it"},
		"worktree that stays":   {func(f *leftovers.Folder) { f.Stays = "scratchpad/wt" }, "holds a worktree that stays: scratchpad/wt"},
		"another's worktree":    {func(f *leftovers.Folder) { f.Nested = "scratchpad/other" }, "holds a worktree of another repository: scratchpad/other"},
		"another's repository":  {func(f *leftovers.Folder) { f.Backs = "/elsewhere/wt" }, "holds the repository of a worktree elsewhere: /elsewhere/wt"},
	}
	for name, test := range cases {
		folder := leftovers.Folder{Session: true, Changed: now.Add(-73 * time.Hour)}
		test.change(&folder)
		if got := folder.Keep(now); got != test.want {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}

func TestSessionFoldersOfTheRepository(t *testing.T) {
	for name, want := range map[string]bool{
		"-home-me-my-repo-js":                           true,
		"-home-me-my-repo-js--claude-worktrees-a-1b2c3": true,
		"-home-me-my-repo-js-next":                      false,
		"-home-me-my-repo-js--claude-worktree":          false,
		"-home-me-my-repo":                              false,
		"-home-me-my-repo-jsx--claude-worktrees-a":      false,
		"-home-me": false,
	} {
		if got := leftovers.HoldsSessions("/home/me/my_repo.js", name); got != want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	for name, want := range map[string]bool{
		"a680d7bb-5fbb-41da-9a6e-65a595aa2c2e":     true,
		"a680d7bb-5fbb-41da-9a6e-65a595aa2c2e.old": false,
		"shared-notes": false,
	} {
		if got := leftovers.IsSession(name); got != want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestBuildOutputHoldingARepositoryStays(t *testing.T) {
	got := idle().KeepBuild(leftovers.Build{Nested: "dist/pages/.git"}, now)
	if want := "holds another Git repository: dist/pages/.git"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBuildOutput(t *testing.T) {
	yes := func() (bool, error) { return true, nil }
	no := func() (bool, error) { return false, nil }
	cases := map[string]struct {
		dir  leftovers.Directory
		want bool
	}{
		"tagged":              {leftovers.Directory{Name: "cache", Tagged: true, Untracked: no, Ignored: no}, true},
		"tagged but tracked":  {leftovers.Directory{Name: "cache", Tagged: true, Tracked: true, Untracked: no, Ignored: yes}, false},
		"tagged, untracked":   {leftovers.Directory{Name: "cache", Tagged: true, Untracked: yes, Ignored: no}, false},
		"named and ignored":   {leftovers.Directory{Name: "node_modules", Untracked: no, Ignored: yes}, true},
		"named, not ignored":  {leftovers.Directory{Name: "build", Untracked: no, Ignored: no}, false},
		"named but tracked":   {leftovers.Directory{Name: "bin", Tracked: true, Untracked: no, Ignored: yes}, false},
		"ignored, other name": {leftovers.Directory{Name: "secrets", Untracked: no, Ignored: yes}, false},
		"named, untracked":    {leftovers.Directory{Name: "build", Untracked: yes, Ignored: yes}, false},
	}
	for name, test := range cases {
		if got, err := test.dir.IsBuildOutput(); err != nil || got != test.want {
			t.Errorf("%s: got %v, %v, want %v", name, got, err, test.want)
		}
	}
	failed := func() (bool, error) { return false, errors.New("git failed") }
	for _, dir := range []leftovers.Directory{
		{Name: "bin", Untracked: no, Ignored: failed},
		{Name: "cache", Tagged: true, Untracked: failed},
	} {
		if build, err := dir.IsBuildOutput(); err == nil || build {
			t.Errorf("a failed Git check on %s: got %v, %v", dir.Name, build, err)
		}
	}
}

func TestWhatARemovalLeftHalfwayMayGo(t *testing.T) {
	yes := func() (bool, error) { return true, nil }
	no := func() (bool, error) { return false, nil }
	for name, test := range map[string]struct {
		dir  leftovers.Directory
		want bool
	}{
		"build output":     {leftovers.Directory{Name: "target" + leftovers.Removing, Untracked: yes, Ignored: yes}, true},
		"a cache":          {leftovers.Directory{Name: "cache" + leftovers.Removing, Tagged: true, Untracked: yes, Ignored: yes}, true},
		"tracked":          {leftovers.Directory{Name: "target" + leftovers.Removing, Tracked: true, Untracked: yes, Ignored: yes}, false},
		"not ignored":      {leftovers.Directory{Name: "target" + leftovers.Removing, Untracked: yes, Ignored: no}, false},
		"another's folder": {leftovers.Directory{Name: "draft" + leftovers.Removing, Untracked: yes, Ignored: yes}, false},
	} {
		if got, err := test.dir.IsBuildOutput(); err != nil || got != test.want {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
	if !leftovers.IsSession("a680d7bb-5fbb-41da-9a6e-65a595aa2c2e" + leftovers.Removing) {
		t.Error("a session's temp folder is no longer one")
	}
	session := leftovers.Folder{Name: "id" + leftovers.Removing, Session: true, Nested: "scratchpad/clone-wt", Changed: now.Add(-73 * time.Hour)}
	if reason := session.Keep(now); reason != "" {
		t.Errorf("a session's temp folder is kept: %s", reason)
	}
	folder := leftovers.Folder{Name: "old" + leftovers.Removing, Unlisted: true, Unique: "main.rs", Changed: now.Add(-73 * time.Hour)}
	if reason := folder.Keep(now); reason != "" {
		t.Errorf("a worktree is kept: %s", reason)
	}
	// It stopped before Git forgot the worktree, so all of it is there.
	folder.Moved = true
	if folder.Keep(now) == "" {
		t.Error("a worktree that Git still lists may go")
	}
}
