package tests

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	notesfiles "github.com/apourman/qbs/core/notes/data"
	notesdomain "github.com/apourman/qbs/core/notes/domain"
	notes "github.com/apourman/qbs/core/notes/usecases"
	projectfiles "github.com/apourman/qbs/core/projects/data"
	projects "github.com/apourman/qbs/core/projects/domain"
	making "github.com/apourman/qbs/core/projects/usecases"
	sharedfiles "github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// anyone lists a project again that nobody removed.
type anyone struct{}

func (anyone) Execute(string) error { return nil }

// house is a computer that a project is brought in to, as qbs on Windows does it: the keys that a
// project was reached with are not on it.
type house struct {
	*machine.Computer
	look    workflows.LookAtOriginalUseCase
	bringIn workflows.BringInProjectUseCase
	copies  projectfiles.Copies
}

func newHouse(t *testing.T, windows bool) *house {
	t.Helper()
	c := machine.New(t, func(forgejo http.Handler) string {
		server := httptest.NewServer(forgejo)
		t.Cleanup(server.Close)
		return server.URL
	})
	if runtime.GOOS != "windows" {
		// The real one would lead to the home of whoever runs the tests.
		machine.Script(t, c.Path("bin", "wsl.exe"), "#!/bin/sh\n[ \"$1 $2 $3\" = '--distribution Ubuntu --exec' ] || { printf 'There is no distribution with the supplied name.\\r\\nError code: Wsl/Service/WSL_E_DISTRO_NOT_FOUND\\r\\n'; exit 255; }\nshift 3\nexec \"$@\"\n")
	}
	settings := projectfiles.Settings{Home: c.Home}
	disk := projectfiles.Disk{Folder: c.Path("repos"), Settings: settings}
	servers := projectfiles.CodeServers{Moved: true, GitHub: projectfiles.GitHub{Settings: settings},
		Forgejo: projectfiles.Forgejo{TokenFile: c.Path(".config", "qbs", "forgejo-token"), SignsIn: true}}
	notesDisk := notesfiles.Disk{Home: c.Home, NotesFolders: func() ([]string, error) { return []string{c.Path("vault")}, nil }}
	moves := func(name string) notesfiles.Moves {
		return notesfiles.Moves{Disk: notesDisk, Dir: c.Path(".config", "qbs", name)}
	}
	claude := notesfiles.ClaudeSettings{Moves: moves("memories")}
	h := &house{Computer: c, copies: projectfiles.Copies{Folder: c.Path("repos")}}
	there := func(place shared.Place) notesdomain.There {
		return notesfiles.There{From: sharedfiles.OpenOriginal(place), WSL: place.WSL, NotesFolders: projectfiles.NotesFoldersOf}
	}
	code := making.NewLookAtOriginalUseCase(windows, disk, projectfiles.Originals{}, servers, h.copies)
	h.look = workflows.NewLookAtOriginalUseCase(code, notes.NewLookAtNotesThereUseCase(there, time.Now))
	h.bringIn = workflows.NewBringInProjectUseCase(code, making.NewBringCodeUseCase(servers, h.copies), making.NewBringFilesUseCase(h.copies),
		notes.NewBringNotesUseCase(there, notesfiles.Brought{Moves: moves("moves")}),
		notes.NewKeepMemoriesUseCase(notesDisk, claude.Moves, claude), anyone{}, making.NewFinishBringingUseCase(h.copies))
	return h
}

// bring brings in and fails the test for a step that fails.
func (h *house) bring(from, name string, paths ...string) workflows.BroughtInProject {
	h.T.Helper()
	done := h.bringIn.Execute(workflows.BringInProjectInput{LookAtOriginalInput: making.LookAtOriginalInput{From: from, Name: name}, Paths: paths, Report: func(step workflows.Step) {
		if step.State == workflows.Failed {
			h.T.Errorf("%s failed: %s", step.Name, step.Text)
		}
	}})
	if done.Refusal != "" || done.Name == "" {
		h.T.Fatalf("not brought in: %+v", done)
	}
	return done
}

// inWSL is how Windows names dir of the stand-in for the Linux in WSL.
func inWSL(dir string) string {
	return `\\wsl.localhost\Ubuntu` + strings.ReplaceAll(dir, "/", `\`)
}

func difference(before, after map[string]string) (changed []string) {
	for at, was := range before {
		if after[at] != was {
			changed = append(changed, at+": "+was+" -> "+after[at])
		}
	}
	for at := range after {
		if _, there := before[at]; !there {
			changed = append(changed, at+" is new")
		}
	}
	return changed
}

func TestAProjectIsBroughtInWholeAndItsOriginalStaysAsItIs(t *testing.T) {
	for _, way := range []string{"a folder", "WSL"} {
		t.Run(way, func(t *testing.T) {
			if way == "WSL" && runtime.GOOS == "windows" {
				t.Skip("the Linux in WSL is this one's stand-in, which only Linux can be")
			}
			h := newHouse(t, way == "WSL")
			old := machine.MakeOriginal(t, h.Home, h.Path("old", "Lantern"))
			// The code server has a commit on next that the folder lacks, and lacks one on main.
			bare := h.Path("forge", "me", "lantern.git")
			machine.Git(t, h.Home, "clone", "-q", "--bare", old.Dir, bare)
			machine.Git(t, h.Home, "clone", "-q", "-b", "next", bare, h.Path("else"))
			machine.Git(t, h.Path("else"), "commit", "-q", "--allow-empty", "-m", "feat: from elsewhere")
			machine.Git(t, h.Path("else"), "push", "-q", "origin", "next")
			machine.Git(t, bare, "update-ref", "refs/heads/main", "v1")
			machine.Git(t, bare, "branch", "-D", "feat/wick", "feat/oil")
			config, err := os.OpenFile(filepath.Join(old.Dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = config.WriteString("[remote \"origin\"]\n\turl = ssh://git@localhost:2222/me/lantern.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n[branch \"next\"]\n\tremote = origin\n\tmerge = refs/heads/next\n")
			config.Close()
			machine.Git(t, old.Dir, "-c", "core.hooksPath=/dev/null", "update-ref", "refs/remotes/origin/main", "v1")
			_ = os.Remove(old.Ran)
			from := old.Dir
			if way == "WSL" {
				from = inWSL(old.Dir)
			}
			before := machine.Snapshot(t, h.Path("old"))

			found, err := h.look.Execute(making.LookAtOriginalInput{From: from})
			if err != nil || found.Refusal != "" {
				t.Fatalf("%q, %v", found.Refusal, err)
			}
			code := found.Original
			if found.Name != "Lantern" || code.Branch != "main" || len(code.Branches) != 4 || code.Server.Problem != "" {
				t.Errorf("found %+v", found)
			}
			for _, branch := range code.Branches {
				want := map[string]projects.Branch{
					"main": {Name: "main", Ahead: 1}, "next": {Name: "next", Newer: true},
					"feat/wick": {Name: "feat/wick", New: true, Ahead: 1}, "feat/oil": {Name: "feat/oil", New: true, Ahead: 1},
				}[branch.Name]
				if branch != want {
					t.Errorf("branch %+v, want %+v", branch, want)
				}
			}
			stays := code.Behind
			if got := strings.Join(slices.Sorted(slices.Values(stays.Unsaved)), " "); got != "level.dat new.txt" || stays.Stashes != 1 {
				t.Errorf("unsaved %q, %d stashes", got, stays.Stashes)
			}
			if len(stays.Trees) != 1 || filepath.Base(stays.Trees[0].Folder) != "Lantern-tree" || stays.Trees[0].Branch != "feat/oil" || stays.Trees[0].Unsaved != 1 {
				t.Errorf("worktrees %+v", stays.Trees)
			}
			if !slices.Contains(stays.Hooks, "post-checkout") || !slices.Contains(stays.Settings, "core.fsmonitor") || slices.Contains(stays.Settings, "user.name") {
				t.Errorf("hooks %v, settings %v", stays.Hooks, stays.Settings)
			}
			kinds := map[string]projects.Ignored{}
			for _, one := range code.Ignored {
				kinds[one.Path] = one
			}
			if len(kinds) != 3 || kinds[".env"].Kind != projects.IsSettings || kinds["node_modules/"].Kind != projects.IsMade || kinds["data/"] != (projects.Ignored{Path: "data/", Files: 2, Bytes: 3, Kind: projects.IsOther}) {
				t.Errorf("Git leaves out %+v", code.Ignored)
			}
			if got := found.Notes; got.Kinds["backlog"] != 1 || got.Kinds["specs"] != 1 || got.Kinds["research"] != 1 || got.Kinds["memory"] != 2 || got.Working {
				t.Errorf("notes %+v", got)
			}
			if list, _ := os.ReadDir(h.Path("repos")); len(list) > 0 {
				t.Errorf("only looking made %v", list)
			}

			done := h.bring(from, "", ".env", "data/")
			if len(done.Left) > 0 || done.Code.Problem != "" || done.Code.Server != "Forgejo" || len(done.Code.Updated) != 1 || done.Code.Updated[0] != (projects.Branch{Name: "next", Behind: 1}) {
				t.Errorf("done: %+v", done)
			}
			if changed := difference(before, machine.Snapshot(t, h.Path("old"))); len(changed) > 0 {
				t.Errorf("the original changed:\n%s", strings.Join(changed, "\n"))
			}
			if ran, err := os.ReadFile(old.Ran); err == nil {
				t.Errorf("programs of the original ran:\n%s", ran)
			}

			dir := h.Path("repos", "Lantern")
			says := func(at string, args ...string) string {
				t.Helper()
				return strings.TrimSpace(machine.Git(t, at, args...))
			}
			for _, ref := range []string{"main", "feat/wick", "feat/oil", "v1"} {
				if got, want := says(dir, "rev-parse", ref), says(old.Dir, "rev-parse", ref); got != want {
					t.Errorf("%s is at %s, not %s", ref, got, want)
				}
			}
			if got := says(dir, "rev-parse", "next"); got != says(bare, "rev-parse", "next") {
				t.Errorf("next is not the server's: %s", got)
			}
			if got := says(dir, "status", "--porcelain"); got != "" {
				t.Errorf("Git sees changes: %s", got)
			}
			if got := says(dir, "stash", "list") + says(dir, "config", "user.name") + says(dir, "rev-parse", "--abbrev-ref", "next@{upstream}") + says(dir, "branch", "--show-current"); got != "Wickorigin/nextmain" {
				t.Errorf("stashes, name, upstream and branch: %q", got)
			}
			for _, name := range []string{"README.md", "run.sh", "ünï côde.txt"} {
				if got, want := h.Read("repos", "Lantern", name), says(old.Dir, "show", "main:"+name)+"\n"; got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
			if got := says(dir, "ls-files", "--stage", "run.sh"); !strings.HasPrefix(got, "100755") {
				t.Errorf("run.sh may not be run any more: %s", got)
			}
			if info, err := os.Stat(filepath.Join(dir, "run.sh")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
				t.Errorf("run.sh is %v, %v", info.Mode(), err)
			}
			if got := h.Read("repos", "Lantern", "data", "map", "one.bin") + h.Read("repos", "Lantern", ".env"); got != "\x00\x01\x02PASSWORD=wick\n" {
				t.Errorf("the picked files hold %q", got)
			}
			if _, err := os.Stat(filepath.Join(dir, "node_modules")); err == nil {
				t.Error("node_modules came along though nobody picked it")
			}
			home := h.Path("vault", "Lantern")
			for at, want := range map[string]string{
				"backlog/items/001-light-it.md": "---\ntitle: Light it\nkind: feature\nstatus: open\n---\n\nSee [the spec](../../specs/light/spec.md).\n",
				"specs/light/spec.md":           "# Light\n", "research/light/oil.md": "# Oil\n",
				"memory/MEMORY.md": "- [Wick](wick.md)\n", "memory/wick.md": "The wick is short.\n",
			} {
				path := filepath.Join(home, filepath.FromSlash(at))
				text, err := os.ReadFile(path)
				if err != nil || string(text) != want {
					t.Errorf("%s = %q, %v", at, text, err)
				} else if info, _ := os.Stat(path); !info.ModTime().Equal(old.Written) {
					t.Errorf("%s has the date %v", at, info.ModTime())
				}
			}
			if card := h.Read("vault", "Lantern", "project.md"); !strings.Contains(card, "code: \"~/repos/Lantern\"\nnotes: here\n") {
				t.Errorf("the card:\n%s", card)
			}
			if got := h.Read("repos", "Lantern", ".claude", "settings.local.json"); !strings.Contains(got, `vault`) {
				t.Errorf("Claude's settings: %s", got)
			}

			// The connection works from the new place, with no password asked.
			t.Setenv("GIT_TERMINAL_PROMPT", "0")
			machine.Git(t, dir, "push", "-q", "origin", "main")
			if says(bare, "rev-parse", "main") != says(dir, "rev-parse", "main") {
				t.Error("a push did not reach the server")
			}
			if h.copies.Unfinished("Lantern") != "" {
				t.Error("it still counts as unfinished")
			}
			// Nothing is left of the work.
			for _, folder := range []string{"repos", "vault"} {
				if list, _ := os.ReadDir(h.Path(folder)); len(list) != 1 {
					t.Errorf("%s holds %v", folder, list)
				}
			}
			if again, err := h.look.Execute(making.LookAtOriginalInput{From: from}); err != nil || !strings.Contains(again.Refusal, "already a project called Lantern") {
				t.Errorf("a second time: %q, %v", again.Refusal, err)
			}
		})
	}
}
