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
		notes.NewKeepMemoriesUseCase(notesDisk, claude.Moves, claude, true, false), anyone{}, making.NewFinishBringingUseCase(h.copies))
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
			if found.Name != "Lantern" || !code.LargeFiles || code.Branch != "main" || len(code.Branches) != 4 || code.Server.Problem != "" {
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
			if len(kinds) != 3 || kinds[".env"].Kind != projects.IsSettings || kinds["node_modules/"].Kind != projects.IsMade || kinds["data/map/"] != (projects.Ignored{Path: "data/map/", Files: 2, Bytes: 3, Kind: projects.IsOther}) {
				t.Errorf("Git leaves out %+v", code.Ignored)
			}
			if got := found.Notes; got.Kinds["backlog"] != 1 || got.Kinds["specs"] != 1 || got.Kinds["research"] != 1 || got.Kinds["memory"] != 2 || got.Working {
				t.Errorf("notes %+v", got)
			}
			if list, _ := os.ReadDir(h.Path("repos")); len(list) > 0 {
				t.Errorf("only looking made %v", list)
			}

			done := h.bring(from, "", ".env", "data/map/")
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
			if got := h.Read("repos", "Lantern", ".git", "lfs", "objects", "4d", "7a", "4d7a"); got != "a large file" {
				t.Errorf("the large file holds %q", got)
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

// plain makes a project of one commit in dir.
func plain(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		at := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	machine.Git(t, dir, "init", "-q", "-b", "main")
	machine.Git(t, dir, "add", ".")
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: start")
}

func TestNotesOfAProjectWhoseQbsMovedThemAlreadyComeFromThere(t *testing.T) {
	for name, linked := range map[string]bool{"by its card": false, "by links beside the code": true} {
		t.Run(name, func(t *testing.T) {
			h := newHouse(t, false)
			dir, home := h.Path("old", "box"), h.Path("vault", "box")
			plain(t, dir, map[string]string{"a.txt": "a", ".gitignore": ".claude\n.specs\n.backlog\n"})
			here := "notes: here\n"
			if linked {
				here = ""
			}
			for at, text := range map[string]string{
				"project.md": "---\nname: \"The box\"\ncode: \"~/old/box\"\n" + here + "save-online: true\n---\n\nMine.\n", "specs/s/spec.md": "# S\n", "backlog/items/001-a.md": "---\ntitle: A\nstatus: open\n---\n",
				"memory/MEMORY.md": "m", "extra/list.txt": "more",
			} {
				at = filepath.Join(home, filepath.FromSlash(at))
				if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if linked {
				machine.Link(t, filepath.Join(home, "specs"), filepath.Join(dir, ".specs"))
				machine.Link(t, filepath.Join(home, "backlog"), filepath.Join(dir, ".backlog"))
			}
			// Claude's settings there name the folder, and the file comes along.
			if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			settings := `{"theme": "plain", ` + shared.MemoryLine(filepath.Join(home, "memory")) + `}`
			if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.local.json"), []byte(settings), 0o644); err != nil {
				t.Fatal(err)
			}
			before := machine.Snapshot(t, home)
			h.bring(dir, "crate", ".claude/")
			if changed := difference(before, machine.Snapshot(t, home)); len(changed) > 0 {
				t.Errorf("the notes there changed: %v", changed)
			}
			for at, want := range map[string]string{"specs/s/spec.md": "# S\n", "memory/MEMORY.md": "m", "extra/list.txt": "more"} {
				if got := h.Read("vault", "crate", filepath.FromSlash(at)); got != want {
					t.Errorf("%s = %q", at, got)
				}
			}
			card := h.Read("vault", "crate", "project.md")
			for _, want := range []string{"name: \"The box\"", "code: \"~/repos/crate\"", "notes: here", "save-online: true", "Mine."} {
				if !strings.Contains(card, want) {
					t.Errorf("no %s in the card:\n%s", want, card)
				}
			}
			said := h.Read("repos", "crate", ".claude", "settings.local.json")
			if !strings.Contains(said, `"theme": "plain"`) || !strings.Contains(said, "crate") || strings.Contains(said, "box") {
				t.Errorf("Claude's settings: %s", said)
			}
		})
	}
}

func TestBranchesThatWentApartAreBothThere(t *testing.T) {
	h := newHouse(t, false)
	dir, bare := h.Path("old", "box"), h.Path("forge", "me", "box.git")
	plain(t, dir, map[string]string{"a.txt": "a"})
	machine.Git(t, h.Home, "clone", "-q", "--bare", dir, bare)
	machine.Git(t, h.Home, "clone", "-q", bare, h.Path("else"))
	machine.Git(t, h.Path("else"), "commit", "-q", "--allow-empty", "-m", "feat: there")
	machine.Git(t, h.Path("else"), "push", "-q")
	machine.Git(t, dir, "remote", "add", "origin", h.URL+"/me/box.git")
	machine.Git(t, dir, "update-ref", "refs/remotes/origin/main", "main")
	machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: here")
	machine.Git(t, h.Path("else"), "push", "-q", "origin", "HEAD:side")
	machine.Git(t, dir, "branch", "side")
	found, err := h.look.Execute(making.LookAtOriginalInput{From: dir})
	if err != nil || len(found.Original.Branches) != 2 || !found.Original.Branches[0].Apart() || !found.Original.Branches[1].Apart() {
		t.Fatalf("%+v, %v", found.Original.Branches, err)
	}
	done := h.bring(dir, "")
	if len(done.Code.Apart) != 2 || done.Code.Apart[0] != (projects.Branch{Name: "main", Ahead: 1, Behind: 1}) {
		t.Errorf("%+v", done.Code)
	}
	if got := machine.Git(t, h.Path("repos", "box"), "log", "--format=%s", "-1", "main") + machine.Git(t, h.Path("repos", "box"), "log", "--format=%s", "-1", "origin/main"); got != "feat: here\nfeat: there\n" {
		t.Errorf("got %s", got)
	}
}

func TestAProjectComesWithoutItsCodeServerAndSaysSo(t *testing.T) {
	h := newHouse(t, false)
	dir := h.Path("old", "box")
	plain(t, dir, map[string]string{"a.txt": "a"})
	machine.Git(t, dir, "remote", "add", "origin", "https://sam:s3cret-word@localhost:1/me/box.git")
	// What the folder last heard of it may be old.
	tree := strings.TrimSpace(machine.Git(t, dir, "rev-parse", "HEAD^{tree}"))
	later := strings.TrimSpace(machine.Git(t, dir, "commit-tree", tree, "-p", "HEAD", "-m", "feat: heard of"))
	machine.Git(t, dir, "update-ref", "refs/remotes/origin/main", later)
	found, err := h.look.Execute(making.LookAtOriginalInput{From: dir})
	if err != nil || found.Original.Server.Problem == "" || strings.Contains(found.Original.Server.Address+found.Original.Server.Problem, "s3cret-word") {
		t.Errorf("%+v, %v", found.Original.Server, err)
	}
	if done := h.bring(dir, ""); done.Code.Problem == "" || strings.Contains(done.Code.Problem, "s3cret-word") {
		t.Errorf("%+v", done.Code)
	} else if len(done.Code.Updated) > 0 {
		t.Errorf("a branch was moved to what the server may no longer have: %+v", done.Code.Updated)
	}
}

func TestAProjectComesFromItsCodeServerAlone(t *testing.T) {
	h := newHouse(t, false)
	plain(t, h.Path("else"), map[string]string{"a.txt": "a", ".specs/s/spec.md": "# S\n"})
	machine.Git(t, h.Path("else"), "branch", "next")
	machine.Git(t, h.Home, "clone", "-q", "--bare", h.Path("else"), h.Path("forge", "me", "box.git"))
	machine.Git(t, h.Home, "clone", "-q", "--bare", h.Path("else"), h.Path("github", "octo", "jar"))
	for address, name := range map[string]string{h.URL + "/me/box": "box", "git@github.com:octo/jar.git": "jar"} {
		found, err := h.look.Execute(making.LookAtOriginalInput{From: address})
		if err != nil || found.Refusal != "" || found.Name != name || found.Original.Branch != "main" {
			t.Fatalf("%s: %+v, %v", address, found, err)
		}
		if done := h.bring(address, ""); done.Code.Problem != "" {
			t.Errorf("%s: %s", address, done.Code.Problem)
		}
		dir := h.Path("repos", name)
		if got := h.Read("vault", name, "specs", "s", "spec.md") + h.Read("repos", name, "a.txt"); got != "# S\na" {
			t.Errorf("%s: %q", address, got)
		}
		machine.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "later")
		machine.Git(t, dir, "push", "-q", "origin", "main")
	}
}

func TestBringingInGoesOnWhereItBrokeOff(t *testing.T) {
	h := newHouse(t, false)
	old := machine.MakeOriginal(t, h.Home, h.Path("old", "Lantern"))
	open := machine.CloseFolder(t, h.Path("vault"))
	in := workflows.BringInProjectInput{LookAtOriginalInput: making.LookAtOriginalInput{From: old.Dir}, Paths: []string{".env"}}
	var failed string
	in.Report = func(step workflows.Step) {
		if step.State == workflows.Failed {
			failed = step.Name
		}
	}
	if done := h.bringIn.Execute(in); done.Name != "" || failed != "notes" {
		t.Fatalf("%q failed: %+v", failed, done)
	}
	open()
	found, err := h.look.Execute(in.LookAtOriginalInput)
	if err != nil || !found.CarriesOn || found.Refusal != "" {
		t.Errorf("%+v, %v", found, err)
	}
	mine := h.Path("repos", "Lantern", ".env")
	if err := os.WriteFile(mine, []byte("PASSWORD=mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if done := h.bring(old.Dir, "", ".env"); done.Code.Branch != "main" {
		t.Errorf("what came of the code is forgotten: %+v", done.Code)
	}
	if got := h.Read("repos", "Lantern", ".env"); got != "PASSWORD=mine\n" {
		t.Errorf("what was written here is gone: %q", got)
	}
	if got := h.Read("vault", "Lantern", "memory", "wick.md"); got != "The wick is short.\n" {
		t.Errorf("got %q", got)
	}
}

func TestWhatIsNoProjectToBringIn(t *testing.T) {
	h := newHouse(t, false)
	dir := h.Path("old", "box")
	plain(t, dir, map[string]string{"a.txt": "a"})
	machine.Git(t, dir, "worktree", "add", "-q", "--detach", h.Path("old", "tree"))
	machine.Git(t, h.Home, "clone", "-q", "--depth=1", "file://"+filepath.ToSlash(dir), h.Path("old", "shallow"))
	for _, name := range []string{"empty", "new"} {
		if err := os.MkdirAll(h.Path("old", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	machine.Git(t, h.Path("old", "new"), "init", "-q")
	plain(t, h.Path("repos", "Taken"), map[string]string{"a.txt": "a"})
	for from, want := range map[string]string{
		h.Path("old", "gone"):    "There is no folder",
		h.Path("old", "empty"):   "that Git keeps",
		h.Path("old", "new"):     "Nothing was saved with Git",
		h.Path("old", "tree"):    "Bring in the project's own folder, " + dir,
		h.Path("old", "shallow"): "only a part of the project's history",
		"box":                    "Write the whole path",
		h.URL + "/me/none.git":   "Forgejo has no repository me/none",
	} {
		found, err := h.look.Execute(making.LookAtOriginalInput{From: from})
		if err != nil || !strings.Contains(found.Refusal, want) {
			t.Errorf("%s: %q, %v", from, found.Refusal, err)
		}
	}
	for name, want := range map[string]string{"taken": "already a project called Taken", "../box": "Give it a name", "nul": "Give it a name"} {
		found, err := h.look.Execute(making.LookAtOriginalInput{From: dir, Name: name})
		if err != nil || !strings.Contains(found.Refusal, want) {
			t.Errorf("%s: %q, %v", name, found.Refusal, err)
		}
	}
	if list, _ := os.ReadDir(h.Path("repos")); len(list) != 1 {
		t.Errorf("something was made: %v", list)
	}
	if runtime.GOOS == "windows" {
		return
	}
	h = newHouse(t, true)
	if _, err := h.look.Execute(making.LookAtOriginalInput{From: `\\wsl$\Debian\home\sam\box`}); err == nil || err.Error() != "WSL has no Linux called Debian." {
		t.Errorf("another Linux: %v", err)
	}
}

func TestASessionThatStillWorksInTheProjectIsNoticed(t *testing.T) {
	for _, windows := range []bool{false, runtime.GOOS != "windows"} {
		h := newHouse(t, windows)
		dir := h.Path("old", "box")
		plain(t, dir, map[string]string{"a.txt": "a"})
		from := dir
		if windows {
			from = inWSL(dir)
		}
		working := func() bool {
			found, err := h.look.Execute(making.LookAtOriginalInput{From: from})
			if err != nil {
				t.Fatal(err)
			}
			return found.Notes.Working
		}
		write := func(at, text string, age time.Duration) {
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(at, time.Now(), time.Now().Add(-age)); err != nil {
				t.Fatal(err)
			}
		}
		claude := h.Path(".claude", "projects", strings.Map(func(r rune) rune {
			if strings.ContainsRune(`/\:._`, r) {
				return '-'
			}
			return r
		}, dir))
		write(filepath.Join(claude, "one.jsonl"), "{}", time.Hour)
		if working() {
			t.Error("a session of an hour ago still works")
		}
		write(claude+"--claude-worktrees-calm-cat/two.jsonl", "{}", time.Minute)
		if !working() {
			t.Error("Claude in a worktree was not noticed")
		}
		if err := os.RemoveAll(h.Path(".claude")); err != nil {
			t.Fatal(err)
		}
		codex := h.Path(".codex", "sessions", filepath.FromSlash(time.Now().Format("2006/01/02")), "s.jsonl")
		cwd := strings.ReplaceAll(filepath.Join(dir, "src"), `\`, `\\`)
		write(codex, `{"payload":{"cwd":"`+cwd+`"}}`+"\n{}\n", time.Minute)
		if !working() {
			t.Error("Codex was not noticed")
		}
		write(codex, `{"payload":{"cwd":"`+cwd[:len(cwd)-6]+`"}}`+"\n", time.Minute)
		if working() {
			t.Error("a Codex session elsewhere counts")
		}
	}
}

func TestAProjectWhoseCommitsAreInAnotherRepository(t *testing.T) {
	h := newHouse(t, false)
	plain(t, h.Path("old", "box"), map[string]string{"a.txt": "a"})
	machine.Git(t, h.Home, "clone", "-q", "--shared", h.Path("old", "box"), h.Path("old", "shared"))
	h.bring(h.Path("old", "shared"), "")
	if err := os.Rename(h.Path("old", "box"), h.Path("old", "gone")); err != nil {
		t.Fatal(err)
	}
	if got := machine.Git(t, h.Path("repos", "shared"), "show", "HEAD:a.txt"); got != "a" {
		t.Errorf("the copy lacks commits: %q", got)
	}
	found, err := h.look.Execute(making.LookAtOriginalInput{From: h.Path("old", "shared"), Name: "again"})
	if err != nil || !strings.Contains(found.Refusal, "which is not there") {
		t.Errorf("%q, %v", found.Refusal, err)
	}
	// One that leads on to yet another could lead anywhere.
	machine.Git(t, h.Home, "clone", "-q", "--shared", h.Path("old", "gone"), h.Path("old", "middle"))
	machine.Git(t, h.Home, "clone", "-q", "--shared", h.Path("old", "middle"), h.Path("old", "last"))
	found, err = h.look.Execute(making.LookAtOriginalInput{From: h.Path("old", "last")})
	if err != nil || !strings.Contains(found.Refusal, "from another one") {
		t.Errorf("%q, %v", found.Refusal, err)
	}
}

func TestNothingThatAProjectNamesIsRunOrFollowed(t *testing.T) {
	h := newHouse(t, false)
	dir := h.Path("old", "box")
	plain(t, dir, map[string]string{"a.txt": "a"})
	ran := h.Path("ran")
	machine.Git(t, dir, "config", "remote.origin.url", "--upload-pack=touch '"+filepath.ToSlash(ran)+"';")
	// On Linux this is one name. Windows would read it as a way to Git's settings.
	odd := filepath.Join(dir, ".git", "lfs", "objects", `..\..\config`)
	if runtime.GOOS != "windows" {
		plain := []byte("[core]\n\tfsmonitor = x\n")
		if err := os.MkdirAll(filepath.Dir(odd), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(odd, plain, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err := h.look.Execute(making.LookAtOriginalInput{From: dir})
	if err != nil || !strings.Contains(found.Original.Server.Problem, "does not go to") {
		t.Errorf("%+v, %v", found.Original.Server, err)
	}
	h.bring(dir, "")
	if _, err := os.Lstat(ran); err == nil {
		t.Error("the address ran a program")
	}
	if config := h.Read("repos", "box", ".git", "config"); strings.Contains(config, "upload-pack") {
		t.Errorf("the address came along:\n%s", config)
	}
	if list, _ := os.ReadDir(h.Path("repos", "box", ".git", "lfs", "objects")); len(list) > 0 {
		t.Errorf("a file that is no large file came: %v", list)
	}
}

func TestALookTakesOnlyACommitFromAWorktreesHEAD(t *testing.T) {
	h := newHouse(t, false)
	dir := h.Path("old", "box")
	plain(t, dir, map[string]string{"a.txt": "a"})
	machine.Git(t, dir, "worktree", "add", "-q", "--detach", h.Path("old", "tree"))
	kept := h.Path("kept")
	for at, text := range map[string]string{kept: "kept", filepath.Join(dir, ".git", "worktrees", "tree", "HEAD"): "--output=" + filepath.ToSlash(kept)} {
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err := h.look.Execute(making.LookAtOriginalInput{From: dir})
	if trees := found.Original.Behind.Trees; err != nil || len(trees) != 1 || trees[0].Loose != 0 {
		t.Errorf("%+v, %v", trees, err)
	}
	if got := h.Read("kept"); got != "kept" {
		t.Errorf("the file outside the project has %q", got)
	}
}

func TestABranchThatGitWouldReadAsAChoiceIsNotCheckedOut(t *testing.T) {
	h := newHouse(t, false)
	dir := h.Path("old", "box")
	plain(t, dir, map[string]string{"a.txt": "a"})
	// Git makes no branch of such a name, but reads one that was written by hand.
	head := strings.TrimSpace(machine.Git(t, dir, "rev-parse", "HEAD"))
	for name, text := range map[string]string{"packed-refs": head + " refs/heads/--detach\n", "HEAD": "ref: refs/heads/--detach\n"} {
		if err := os.WriteFile(filepath.Join(dir, ".git", name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var said string
	h.bringIn.Execute(workflows.BringInProjectInput{LookAtOriginalInput: making.LookAtOriginalInput{From: dir}, Report: func(step workflows.Step) {
		if step.State == workflows.Failed {
			said += step.Text
		}
	}})
	if !strings.Contains(said, "a branch named --detach") {
		t.Errorf("said %q", said)
	}
}

func TestEndsOfLinesAndWorktreesThatCannotBeRead(t *testing.T) {
	h := newHouse(t, false)
	dir := h.Path("old", "box")
	plain(t, dir, map[string]string{"a.txt": "one\ntwo\n"})
	machine.Git(t, dir, "config", "core.autocrlf", "true")
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, dir, "checkout", "-q", "--", "a.txt")
	machine.Git(t, dir, "worktree", "add", "-q", "-b", "side", h.Path("old", "tree"))
	if err := os.WriteFile(filepath.Join(dir, ".git", "worktrees", "tree", "index"), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	found, err := h.look.Execute(making.LookAtOriginalInput{From: dir})
	if err != nil || len(found.Original.Behind.Trees) != 1 || found.Original.Behind.Trees[0].Branch != "side" {
		t.Errorf("%+v, %v", found.Original.Behind.Trees, err)
	}
	h.bring(dir, "")
	if got := h.Read("repos", "box", "a.txt"); got != "one\r\ntwo\r\n" {
		t.Errorf("got %q", got)
	}
}

func TestWhereTheKeysAreAnAddressStaysAsItIs(t *testing.T) {
	h := newHouse(t, false)
	dir := h.Path("old", "box")
	plain(t, dir, map[string]string{"a.txt": "a"})
	machine.Git(t, h.Home, "clone", "-q", "--bare", dir, h.Path("forge", "me", "box.git"))
	address := h.URL + "/me/box.git"
	servers := projectfiles.CodeServers{Forgejo: projectfiles.Forgejo{TokenFile: h.Path(".config", "qbs", "forgejo-token")}}
	if _, err := servers.Connect(dir, address); err != nil {
		t.Log(err) // without keys or a kept token, Git may not reach it
	}
	if got := strings.TrimSpace(machine.Git(t, dir, "config", "remote.origin.url")); got != address {
		t.Errorf("origin = %q, want %q", got, address)
	}
}

func TestAProjectsOwnFilesDoNotChooseNotesOutsideIt(t *testing.T) {
	h := newHouse(t, false)
	dir := h.Path("old", "box")
	plain(t, dir, map[string]string{"a.txt": "a", ".gitignore": ".claude\n.research\n.specs\n", ".backlog/items/001-a.md": "---\ntitle: A\nstatus: open\n---\n"})
	keys, other := h.Path("keys"), h.Path("vault", "other")
	for at, text := range map[string]string{
		filepath.Join(keys, "id"): "secret", filepath.Join(other, "research", "theirs.md"): "theirs",
		filepath.Join(other, "project.md"): "---\ncode: \"~/old/other\"\nnotes: here\nsave-online: true\n---\n", filepath.Join(dir, ".claude", "settings.local.json"): "{" + shared.MemoryLine(keys) + ", " + shared.MemoryLine(keys) + "}",
	} {
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	machine.Link(t, filepath.Join(other, "research"), filepath.Join(dir, ".research"))
	machine.Link(t, keys, filepath.Join(dir, ".specs"))
	real := func(path string) string {
		found, err := sharedfiles.RealPath(path)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	found, err := h.look.Execute(making.LookAtOriginalInput{From: dir})
	if err != nil {
		t.Fatal(err)
	}
	var asked []string
	for _, one := range found.Notes.Pointed {
		asked = append(asked, one.Folder)
	}
	slices.Sort(asked)
	if want := []string{real(keys), real(filepath.Join(other, "research"))}; !slices.Equal(asked, want) || found.Notes.Files != 1 {
		t.Errorf("asked about %v, not %v, with %d other files", asked, want, found.Notes.Files)
	}

	done := h.bring(dir, "crate")
	if len(done.Stayed) != 2 {
		t.Errorf("stayed: %v", done.Stayed)
	}
	for at := range machine.Snapshot(t, h.Path("vault", "crate")) {
		if base := filepath.Base(at); base == "id" || base == "theirs.md" {
			t.Errorf("%s was taken without a yes", at)
		}
	}
	if said := h.Read("repos", "crate", ".claude", "settings.local.json"); strings.Contains(said, "keys") {
		t.Errorf("a setting still names the folder: %s", said)
	}
	// A card from there says what becomes of another project's notes.
	if card := h.Read("vault", "crate", "project.md"); strings.Contains(card, "save-online: true") {
		t.Errorf("the other project's card came along:\n%s", card)
	}

	// The user sees the one folder and says yes to it.
	done = h.bringIn.Execute(workflows.BringInProjectInput{LookAtOriginalInput: making.LookAtOriginalInput{From: dir, Name: "chest"},
		Folders: []string{real(filepath.Join(other, "research"))}, Report: func(workflows.Step) {}})
	if done.Name != "chest" || h.Read("vault", "chest", "research", "theirs.md") != "theirs" || len(done.Stayed) != 1 {
		t.Errorf("after a yes: %+v", done)
	}
	if _, err := os.Stat(h.Path("vault", "chest", "specs", "id")); err == nil {
		t.Error("the folder without a yes came along")
	}
}

func TestAProjectsOwnLinkIntoItsNotesNeedsNoYesBesideARealFolder(t *testing.T) {
	h := newHouse(t, false)
	dir, home := h.Path("old", "box"), h.Path("vault", "box")
	plain(t, dir, map[string]string{"a.txt": "a", ".gitignore": ".research\n", ".backlog/items/001-a.md": "---\ntitle: A\nstatus: open\n---\n"})
	for at, text := range map[string]string{"project.md": "---\ncode: \"~/old/box\"\n---\n", "research/a.md": "a"} {
		at = filepath.Join(home, filepath.FromSlash(at))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	machine.Link(t, filepath.Join(home, "research"), filepath.Join(dir, ".research"))
	found, err := h.look.Execute(making.LookAtOriginalInput{From: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Notes.Pointed) > 0 || found.Notes.Files != 2 {
		t.Errorf("asked about %v, with %d files", found.Notes.Pointed, found.Notes.Files)
	}
}
