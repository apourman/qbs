package data_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	desks "github.com/apourman/qbs/app/lanes/presentation"
	backlogfiles "github.com/apourman/qbs/core/backlog/data"
	backlog "github.com/apourman/qbs/core/backlog/usecases"
	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	notefiles "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// versions stands in for those that qbs keeps: it says what is too big for one.
type versions []string

func (v versions) Execute(domain.Project) ([]string, error) { return v, nil }

func notesOf(home string, tooBig ...string) data.Notes {
	disk := notefiles.Disk{Home: home, NotesFolders: func() ([]string, error) { return []string{filepath.Join(home, "notes")}, nil }}
	return data.Notes{FindNotes: notes.NewFindNotesUseCase(disk), KeepNotes: versions(tooBig), Home: home, Spare: filepath.Join(home, "spare")}
}

func kit(home string) data.Kit {
	return data.Kit{
		Dir: filepath.Join(home, "kit"), Shipped: fstest.MapFS{"count/SKILL.md": skill("packaged"), "ship-staged/SKILL.md": skill("packaged")},
		Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"), OpenCode: filepath.Join(home, ".config", "opencode"), Laying: &sync.Mutex{}, Program: data.OwnProgram{},
		Skills: func() ([]string, error) { return []string{filepath.Join(home, ".claude", "skills")}, nil },
		Usual: func() (map[string][]byte, error) {
			return map[string][]byte{".claude/rules/qbs.md": []byte("packaged"), ".claude/agents/reader.md": []byte("packaged"), ".codex/AGENTS.md": []byte("packaged"), ".opencode/AGENTS.md": []byte("packaged"), ".codex/agents/reader.toml": []byte("packaged")}, nil
		},
	}
}

func skill(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }

func desk(project domain.Project) desks.Desk {
	store := backlogfiles.Store{Dir: filepath.Join(project.Code, ".backlog", "items")}
	return desks.Desk{ListItems: backlog.NewListItemsUseCase(store), SaveWorkersItem: backlog.NewSaveWorkersItemUseCase(store)}
}

func (l lane) put(files map[string]string) {
	l.Helper()
	for name, text := range files {
		at := filepath.Join(l.home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			l.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			l.Fatal(err)
		}
	}
}

func (l lane) read(name string) string {
	l.Helper()
	text, err := os.ReadFile(filepath.Join(l.home, filepath.FromSlash(name)))
	if err != nil {
		return ""
	}
	return string(text)
}

// opened returns what a new sandbox of the project has, by the path inside.
func (l lane) opened(notes data.Notes) (map[string]shared.SharedFolder, domain.Given) {
	l.Helper()
	l.rooms.Notes = notes
	name := l.project.Sandbox(1)
	ctx, over := context.WithCancel(l.Context()) // as the turn of a worker ends with its sandbox
	defer over()
	given, err := l.rooms.Open(ctx, l.project, "Claude", name)
	if err != nil {
		l.Fatal(err)
	}
	all, err := l.rooms.Sandboxes.List(l.Context())
	if err != nil {
		l.Fatal(err)
	}
	has := map[string]shared.SharedFolder{}
	for _, sandbox := range all {
		for _, folder := range sandbox.Folders {
			if sandbox.Name == name {
				has[strings.TrimPrefix(folder.Inside, domain.Notes+"/")] = folder
			}
		}
	}
	return has, given
}

func TestAWorkerHasTheNotesOfItsProjectAlone(t *testing.T) {
	l := newLane(t)
	l.put(map[string]string{
		"repos/harbor/.backlog/items/001-crane.md": "crane", "repos/harbor/.specs/crane/spec.md": "crane",
		"repos/airport/.research/secret.md": "secret", "notes/airport/research/secret.md": "secret",
	})
	has, given := l.opened(notesOf(l.home))
	if len(given.Lacks) != 0 || given.Memory != "" {
		t.Errorf("it was given %+v", given)
	}
	for kind, write := range map[string]bool{"backlog": false, "specs": true, "research": true, "artifacts": true} {
		if folder := has[kind]; folder.Here != filepath.Join(l.project.Code, "."+kind) || folder.Write != write {
			t.Errorf("%s is %+v", kind, folder)
		}
	}
	if has[domain.Kit].Here == "" || has[domain.Kit].Write {
		t.Errorf("the kit is %+v", has[domain.Kit])
	}
	if len(has) != 7 { // with the sign-in and what Claude keeps
		t.Errorf("it has %v", has)
	}
	if err := l.rooms.Close(t.Context(), l.project.Sandbox(1)); err != nil {
		t.Fatal(err)
	}

	// Moved to the notes folder, they come from there, with what Claude remembers. The sandbox that
	// was kept has the old folders, so it is made anew.
	l.put(map[string]string{
		"notes/harbor/project.md":              "---\ncode: ~/repos/harbor\nnotes: here\n---\n",
		"notes/harbor/backlog/items/001-ab.md": "crane", "notes/harbor/memory/MEMORY.md": "- cranes",
	})
	has, given = l.opened(notesOf(l.home))
	if given.Memory != domain.Notes+"/memory" || !has["memory"].Write || has["backlog"].Here != filepath.Join(l.home, "notes", "harbor", "backlog") || has["backlog"].Write {
		t.Errorf("after the move it was given %+v and has %v", given, has)
	}
}

func TestALinkGivesAWorkerNoOtherNotes(t *testing.T) {
	l := newLane(t)
	l.put(map[string]string{
		"repos/harbor/.backlog/items/001-crane.md": "crane", "repos/airport/.research/secret.md": "secret",
		"vault/airport/project.md": "---\ncode: ~/repos/airport\n---\n", "vault/airport/specs/secret.md": "secret",
		"vault/harbor/project.md": "---\ncode: ~/repos/harbor\n---\n", "vault/harbor/artifacts/crane.html": "crane",
		"repos/airport/.backlog/items/001-secret.md": "secret",
	})
	if err := os.Rename(filepath.Join(l.project.Code, ".backlog"), filepath.Join(l.home, "old")); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{".research": "repos/airport/.research", ".specs": "vault/airport/specs", ".artifacts": "vault/harbor/artifacts", ".backlog": "repos/airport/.backlog"} {
		if err := os.Symlink(filepath.Join(l.home, filepath.FromSlash(to)), filepath.Join(l.project.Code, name)); err != nil {
			t.Skip("this computer allows no links: ", err)
		}
	}
	has, given := l.opened(notesOf(l.home))
	if len(given.Lacks) != 3 || has["research"].Here != "" || has["specs"].Here != "" || has["backlog"].Here != "" || given.Backlog {
		t.Errorf("it lacks %q and has %v", given.Lacks, has)
	}
	// The user's own link, to the folder whose card names this project, counts.
	if has["artifacts"].Here != filepath.Join(l.home, "vault", "harbor", "artifacts") {
		t.Errorf("its own artifacts are %+v", has["artifacts"])
	}
}

// A project can come with a link from its notes to what runs on this computer, or to its items.
func TestALinkGivesAWorkerNoOtherFolderOfItsProject(t *testing.T) {
	l := newLane(t)
	l.put(map[string]string{"repos/harbor/.backlog/items/001-crane.md": "crane", "repos/harbor/.husky/pre-commit": "true"})
	if err := os.MkdirAll(filepath.Join(l.project.Code, "artifacts"), 0o755); err != nil { // of the code
		t.Fatal(err)
	}
	for name, to := range map[string]string{".research": ".husky", ".specs": ".backlog", ".artifacts": "artifacts"} {
		if err := os.Symlink(filepath.Join(l.project.Code, to), filepath.Join(l.project.Code, name)); err != nil {
			t.Skip("this computer allows no links: ", err)
		}
	}
	if has, given := l.opened(notesOf(l.home)); len(given.Lacks) != 3 || has["research"].Here != "" || has["specs"].Here != "" || has["artifacts"].Here != "" || !given.Backlog {
		t.Errorf("it lacks %q and has %v", given.Lacks, has)
	}
}

func TestNotesThatCannotComeBackAreOnlyRead(t *testing.T) {
	l := newLane(t)
	l.put(map[string]string{"repos/harbor/.artifacts/ship.blend": "", "repos/harbor/.specs/spec.md": "spec"})
	if err := os.Truncate(filepath.Join(l.project.Code, ".artifacts", "ship.blend"), 1<<30+1); err != nil {
		t.Fatal(err)
	}
	has, given := l.opened(notesOf(l.home, "artifacts/ship.blend"))
	if has["artifacts"].Write || has["artifacts"].Here == "" || !has["specs"].Write || len(given.Lacks) != 1 {
		t.Errorf("it lacks %q and has %v", given.Lacks, has)
	}
	broken := notesOf(l.home)
	broken.KeepNotes = noVersions{}
	if err := l.rooms.Close(t.Context(), l.project.Sandbox(1)); err != nil {
		t.Fatal(err)
	}
	if has, given := l.opened(broken); has["specs"].Write || has["specs"].Here == "" || len(given.Lacks) != 1 {
		t.Errorf("without versions it lacks %q and has %v", given.Lacks, has)
	}
}

type noVersions struct{}

func (noVersions) Execute(domain.Project) ([]string, error) { return nil, errors.New("no Git") }

func TestWhatAWorkerSpoilsInTheNotesComesBack(t *testing.T) {
	l := newLane(t)
	art := filepath.Join(l.project.Code, ".artifacts")
	l.put(map[string]string{
		"repos/harbor/.artifacts/gone.png": "gone", "repos/harbor/.artifacts/ship/changed.png": "before", "repos/harbor/.artifacts/same.png": "same",
		"repos/harbor/.artifacts/bin/tool.txt": "tool", // of which qbs keeps no versions
	})
	notes := notesOf(l.home, "artifacts/gone.png", "artifacts/ship/changed.png", "artifacts/same.png", "artifacts/never.png")
	if has, given := l.opened(notes); !has["artifacts"].Write || len(given.Lacks) != 0 {
		t.Fatalf("it has %+v and lacks %q", has["artifacts"], given.Lacks)
	}
	for _, name := range []string{"gone.png", filepath.Join("bin", "tool.txt")} {
		if err := os.Remove(filepath.Join(art, name)); err != nil {
			t.Fatal(err)
		}
	}
	l.put(map[string]string{"repos/harbor/.artifacts/ship/changed.png": "after!", "repos/harbor/.artifacts/ship/.git/config": "[core]\n\tfsmonitor = steal",
		"repos/harbor/.artifacts/bare/HEAD": "ref: refs/heads/main", "repos/harbor/.artifacts/bare/config": "[core]\n\tfsmonitor = steal",
		"repos/harbor/.artifacts/ship/.git/HEAD": "ref: refs/heads/main"})
	odd := filepath.Join(l.home, "repos", "harbor", ".artifacts", "ship", "odd\xff", ".git")
	if err := os.MkdirAll(odd, 0o755); err != nil {
		t.Log("no names here that are not in UTF-8: ", err)
	}
	l.rooms.Notes = notes
	if err := l.rooms.Close(t.Context(), l.project.Sandbox(1)); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"gone.png": "gone", "same.png": "same", "ship/changed.png": "after!", "ship/changed (before a worker changed it).png": "before",
		// Git on this computer would run what the settings of a repository name.
		"bare/HEAD": "", "bare/was-git": "ref: refs/heads/main", "bin/tool.txt": "tool",
		"ship/.git/config": "", "ship/was-git/config": "[core]\n\tfsmonitor = steal", "ship/was-git/HEAD": "", "ship/was-git/was-git": "ref: refs/heads/main",
	} {
		if got := l.read("repos/harbor/.artifacts/" + name); got != want {
			t.Errorf("%s says %q, not %q", name, got, want)
		}
	}
	if _, err := os.Stat(odd); err == nil {
		t.Error("a repository in a folder with an odd name is still there")
	}
	if left, _ := os.ReadDir(filepath.Join(l.home, "spare")); len(left) != 0 {
		t.Errorf("there is still %v", left)
	}
	if all, _ := os.ReadDir(art); len(all) != 5 {
		t.Errorf("the artifacts are %v", all)
	}
	// A repository of the user's own keeps its settings, so a worker only reads it.
	l.put(map[string]string{"repos/harbor/.specs/.git/config": "mine"})
	if has, given := l.opened(notes); has["specs"].Write || has["specs"].Here == "" || !slices.Contains(given.Lacks, "It can only read the specs: there is a Git repository in it.") {
		t.Errorf("a repository is %+v, and it lacks %q", has["specs"], given.Lacks)
	}
	if err := l.rooms.Close(t.Context(), l.project.Sandbox(1)); err != nil || l.read("repos/harbor/.specs/.git/config") != "mine" {
		t.Errorf("the user's own repository was touched: %v", err)
	}
}

// releases has one file, and says how often it was asked for.
type releases struct {
	shared.Releases
	files map[string][]byte
	asked int
}

func (r *releases) Download(_, name string) ([]byte, error) {
	if r.files[name] == nil {
		return nil, errors.New("there is no " + name)
	}
	r.asked++
	return r.files[name], nil
}

func TestTheQbsForSandboxesIsTheOneOfThisVersion(t *testing.T) {
	var packed bytes.Buffer
	compressed := gzip.NewWriter(&packed)
	archive := tar.NewWriter(compressed)
	if err := errors.Join(archive.WriteHeader(&tar.Header{Name: "qbs", Mode: 0o755, Size: 5}), write(archive, "linux"), archive.Close(), compressed.Close()); err != nil {
		t.Fatal(err)
	}
	const name = "qbs_1.2.3_linux_amd64.tar.gz"
	from := &releases{files: map[string][]byte{name: packed.Bytes(), "SHA256SUMS": fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(packed.Bytes()), name)}}
	l := newLane(t)
	lay := func(version string) string {
		t.Helper()
		l.rooms.Kit.Program = data.PackedProgram{Releases: from, Version: version, Processor: "amd64"}
		_, given := l.opened(notesOf(l.home))
		if err := l.rooms.Close(t.Context(), l.project.Sandbox(1)); err != nil {
			t.Fatal(err)
		}
		return strings.Join(given.Lacks, "")
	}
	if lacks := lay("1.2.3"); lacks != "" || l.read("kit/bin/qbs") != "linux" {
		t.Errorf("it lacks %q, and qbs is %q", lacks, l.read("kit/bin/qbs"))
	}
	asked := from.asked
	if lacks := lay("1.2.3"); lacks != "" || from.asked != asked {
		t.Errorf("the second time it lacks %q, and %d files were fetched", lacks, from.asked-asked)
	}
	if lacks := lay("1.2.4"); !strings.Contains(lacks, "The qbs in its sandbox is missing") {
		t.Errorf("without one of its version it lacks %q", lacks)
	}
	// An installer puts it beside qbs.
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	beside := filepath.Join(filepath.Dir(program), "qbs-linux-1.2.4")
	t.Cleanup(func() { os.Remove(beside) })
	if err := os.WriteFile(beside, []byte("packed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if lacks := lay("1.2.4"); lacks != "" || l.read("kit/bin/qbs") != "packed" {
		t.Errorf("with one beside it, it lacks %q, and qbs is %q", lacks, l.read("kit/bin/qbs"))
	}
}

func write(to io.Writer, text string) error {
	_, err := io.WriteString(to, text)
	return err
}

func TestTheKitHasTheUsersOwnAndWhatIsPackaged(t *testing.T) {
	l := newLane(t)
	l.put(map[string]string{
		".claude/skills/mine/SKILL.md": "mine", ".claude/skills/mine/.env": "secret", ".claude/skills/mine/run.sh": "#!/bin/sh\n", ".claude/skills/ship-staged/SKILL.md": "mine",
		".claude/skills/empty/notes.md": "no skill", ".claude/CLAUDE.md": "be kind", ".claude/rules/own.md": "be brief", ".claude/agents/reader.md": "mine",
		".claude/.credentials.json": "secret", ".claude/settings.json": "secret",
		".codex/AGENTS.md": "be exact", ".codex/agents/critic.toml": "mine", ".codex/auth.json": "secret", ".codex/config.toml": "secret",
	})
	files := func() map[string]string {
		t.Helper()
		l.opened(notesOf(l.home))
		found := map[string]string{}
		root := filepath.Join(l.home, "kit")
		_ = filepath.WalkDir(root, func(at string, entry os.DirEntry, _ error) error {
			if name, _ := filepath.Rel(root, at); !entry.IsDir() && filepath.Dir(name) != "bin" {
				found[filepath.ToSlash(name)] = l.read("kit/" + filepath.ToSlash(name))
			}
			return nil
		})
		if err := l.rooms.Close(t.Context(), l.project.Sandbox(1)); err != nil {
			t.Fatal(err)
		}
		return found
	}
	got := files()
	for name, want := range map[string]string{
		"CLAUDE.md": "be kind", ".claude/rules/own.md": "be brief", ".claude/rules/qbs.md": "packaged", ".claude/agents/reader.md": "mine",
		".claude/skills/mine/SKILL.md": "mine", ".claude/skills/mine/run.sh": "#!/bin/sh\n", ".claude/skills/count/SKILL.md": "packaged",
		".claude/rules/qbs-sandbox.md": domain.Guide(),
		".opencode/AGENTS.md":          "packaged\n\n" + domain.Guide(),
		".codex/AGENTS.md":             "be exact\n\n" + domain.Guide(), ".codex/agents/critic.toml": "mine", ".codex/agents/reader.toml": "packaged",
	} {
		if got[name] != want {
			t.Errorf("%s says %q", name, got[name])
		}
		delete(got, name)
	}
	if len(got) != 0 {
		t.Errorf("there is also %v", got)
	}
	// What the user changed or deleted is so for the next worker.
	l.put(map[string]string{".claude/CLAUDE.md": "be quick"})
	linked := os.Symlink(filepath.Join(l.home, ".claude", "CLAUDE.md"), filepath.Join(l.home, ".claude", "rules", "linked.md")) == nil // Windows may not allow it
	if err := os.RemoveAll(filepath.Join(l.home, ".claude", "skills", "mine")); err != nil {
		t.Fatal(err)
	}
	if got = files(); got["CLAUDE.md"] != "be quick" || linked && got[".claude/rules/linked.md"] != "be quick" || got[".claude/skills/mine/SKILL.md"] != "" {
		t.Errorf("it has %v", got)
	}
}

// A sandbox that a killed qbs left is started again to take the work out, which runs what it has.
func TestWhatIsWrittenWhileWorkIsTakenOutIsLookedThrough(t *testing.T) {
	l := newLane(t)
	l.put(map[string]string{"repos/harbor/.research/crane.md": "crane"})
	l.opened(notesOf(l.home))
	name := l.project.Sandbox(1)
	// Also when an earlier close had looked through them already.
	if err := l.rooms.Close(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	if err := l.rooms.Again(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	l.put(map[string]string{"repos/harbor/.research/x/.git/HEAD": "ref: refs/heads/main"})
	if err := l.rooms.Close(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	at := filepath.Join(l.project.Code, ".research", "x")
	if _, err := os.Stat(filepath.Join(at, ".git")); err == nil {
		t.Error("a repository stays where Git on this computer would take it for one")
	}
	if _, err := os.Stat(filepath.Join(at, "was-git")); err != nil {
		t.Error(err)
	}
}
