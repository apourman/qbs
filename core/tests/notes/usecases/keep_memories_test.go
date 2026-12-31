package usecases_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// remembering is a computer whose project x has its notes in the notes folder and memories in
// Claude's own.
type remembering struct {
	*computer
	claude notes.ClaudeSettings
	// own is Claude's folder, and with the one beside the notes.
	own, with string
	settings  string
}

func TestANewProjectTakesNothingThatClaudeRememberedForItsPath(t *testing.T) {
	r := newRemembering(t) // Claude's folder holds what a deleted project at this path left
	r.keep()               // that project had them copied, and it is gone with its notes and settings
	r.write(r.own, map[string]string{"later.md": "of the old one\n"})
	for _, gone := range []string{r.with, filepath.Dir(r.settings)} {
		if err := os.RemoveAll(gone); err != nil {
			t.Fatal(err)
		}
	}
	before := map[string]string{"MEMORY.md": "- [A](a.md)\n", "a.md": "See [b](b.md)\n", "later.md": "of the old one\n"}
	for range 2 { // and made again after a failed try
		kept, err := app.NewKeepMemoriesUseCase(r.disk, r.moves, r.claude, true, true).Execute(r.project)
		if err != nil || kept.Refusal != "" || kept.Compared != 0 {
			t.Fatalf("keeping: %+v, %v", kept, err)
		}
		r.says(r.settings, r.with)
		r.is("with the notes", r.with, map[string]string{})
		r.is("in the old folder", r.own, before)
	}
	// Nothing there counts as written since, so nothing brings it along later.
	if shown := r.shown(); len(shown.Changed) != 0 {
		t.Errorf("shown: %+v", shown)
	}
	r.keep()
	r.is("with the notes", r.with, map[string]string{})
}

func newRemembering(t *testing.T) remembering {
	c := newComputer(t)
	if err := os.Remove(filepath.Join(c.project, ".git")); err != nil {
		t.Fatal(err)
	}
	machine.Git(t, c.project, "init", "-q", "-b", "main")
	c.write(c.notes, map[string]string{"project.md": "---\ncode: \"~/repos/x\"\nnotes: here\n---\n", "specs/one/spec.md": "# One\n"})
	moves := data.Moves{Disk: c.disk, Dir: filepath.Join(c.home, "memories")}
	r := remembering{c, data.ClaudeSettings{Moves: moves}, c.disk.ClaudeMemory(c.project), filepath.Join(c.notes, "memory"), filepath.Join(c.project, ".claude", "settings.local.json")}
	r.moves = moves
	c.write(r.own, map[string]string{"MEMORY.md": "- [A](a.md)\n", "a.md": "See [b](b.md)\n"})
	return r
}

func (r remembering) shown() app.ShownMemories {
	r.t.Helper()
	shown, err := app.NewShowMemoriesUseCase(r.disk, r.moves, r.claude, func() time.Time { return written.Add(time.Hour) }).Execute(r.project)
	if err != nil {
		r.t.Fatal(err)
	}
	return shown
}

func (r remembering) keep() app.KeptMemories {
	r.t.Helper()
	kept, err := app.NewKeepMemoriesUseCase(r.disk, r.moves, r.claude, false, false).Execute(r.project)
	if err != nil {
		r.t.Fatal(err)
	}
	return kept
}

func (r remembering) goBack() app.OldMemories {
	r.t.Helper()
	back, err := app.NewUseOldMemoriesUseCase(r.disk, r.moves, r.claude).Execute(r.project)
	if err != nil {
		r.t.Fatal(err)
	}
	return back
}

func (r remembering) deleteOld(missing ...string) app.LetGo {
	r.t.Helper()
	gone, err := app.NewLetOldMemoriesGoUseCase(r.disk, r.moves, r.claude).Execute(app.LetOldMemoriesGoInput{Project: r.project, Missing: missing})
	if err != nil {
		r.t.Fatal(err)
	}
	return gone
}

// says fails unless the settings file at path names the folder dir, as Claude reads it.
func (r remembering) says(path, dir string) {
	r.t.Helper()
	var settings map[string]any
	text, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(text, &settings)
	}
	if got, _ := settings[shared.MemorySetting].(string); err != nil || got != dir {
		r.t.Errorf("%s names %q, want %q: %v", path, got, dir, err)
	}
}

func (r remembering) gone(path string) {
	r.t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		r.t.Errorf("%s is there: %v", path, err)
	}
}

func TestClaudeKeepsMemoriesWithTheNotesAndGoesBack(t *testing.T) {
	r := newRemembering(t)
	all := map[string]string{"MEMORY.md": "- [A](a.md)\n", "a.md": "See [b](b.md)\n"}
	exclude := filepath.Join(r.project, ".git", "info", "exclude")
	before, _ := os.ReadFile(exclude)

	shown := r.shown()
	if shown.State != notes.InOwnFolder || shown.Now != r.own || shown.Home != r.with || shown.Files != 2 || shown.Back || shown.Working {
		t.Errorf("before: %+v", shown)
	}
	if want := []notes.Setting{{File: r.settings, New: true, Line: shared.MemoryLine(r.with)}, {File: exclude, New: len(before) == 0, Line: "**/.claude/settings.local.json", ForGit: true}}; !slices.Equal(shown.Settings, want) {
		t.Errorf("it would change %+v, want %+v", shown.Settings, want)
	}
	r.gone(r.settings)

	if kept := r.keep(); kept.Refusal != "" || kept.Compared != 2 {
		t.Fatalf("keeping: %+v", kept)
	}
	r.says(r.settings, r.with)
	r.is("with the notes", r.with, all)
	r.is("the old ones", r.own, all)
	if status := machine.Git(t, r.project, "status", "--porcelain"); status != "" {
		t.Errorf("Git shows %q", status)
	}
	if info, err := os.Stat(filepath.Join(r.with, "a.md")); err != nil || !info.ModTime().Equal(written) {
		t.Errorf("the date is another: %v, %v", info, err)
	}
	if shown = r.shown(); shown.State != notes.WithNotes || shown.Old != r.own || !shown.Back || len(shown.Settings)+len(shown.Changed) > 0 {
		t.Errorf("after: %+v", shown)
	}
	found, err := app.NewFindNotesUseCase(r.disk).Execute(r.project)
	if at := found.Folders[shared.Memory]; err != nil || at.Path != r.with || !at.There {
		t.Errorf("qbs shows those in %+v, %v", at, err)
	}

	r.write(r.with, map[string]string{"new.md": "New\n"})
	back := r.goBack()
	if back.Refusal != "" || back.Now != r.own || back.Brought != 1 || len(back.Left)+len(back.Others) > 0 {
		t.Errorf("going back: %+v", back)
	}
	all["new.md"] = "New\n"
	r.is("Claude's own", r.own, all)
	r.is("with the notes", r.with, map[string]string{})
	r.gone(filepath.Dir(r.settings))
	if after, _ := os.ReadFile(exclude); string(after) != string(before) {
		t.Errorf("Git's file has %q, and had %q", after, before)
	}
	if shown = r.shown(); shown.State != notes.InOwnFolder || shown.Now != r.own {
		t.Errorf("after going back: %+v", shown)
	}
}

func TestAnOldSessionStillWritesInTheOldFolder(t *testing.T) {
	r := newRemembering(t)
	r.keep()
	r.write(r.own, map[string]string{"late.md": "Late\n", "a.md": "Old session\n"})
	r.write(r.with, map[string]string{"a.md": "New session\n"})
	if shown := r.shown(); !slices.Equal(shown.Changed, []string{"memory/a.md", "memory/late.md"}) {
		t.Errorf("written there since: %v", shown.Changed)
	}
	if err := os.Remove(filepath.Join(r.with, "MEMORY.md")); err != nil {
		t.Fatal(err)
	}
	if gone := r.deleteOld(); !strings.Contains(gone.Refusal, "memory/MEMORY.md") {
		t.Errorf("deleting what only the old folder has: %+v", gone)
	}
	if gone := r.deleteOld("memory/MEMORY.md"); gone.Refusal != "" || gone.Deleted != 3 {
		t.Errorf("deleting: %+v", gone)
	}
	r.gone(r.own)
	all := map[string]string{"late.md": "Late\n", "a.md": "New session\n", "a (from the old folder).md": "Old session\n"}
	r.is("with the notes", r.with, all)
	if shown := r.shown(); shown.Old != "" || !shown.Back {
		t.Errorf("after deleting: %+v", shown)
	}
	// There is still a way back, with everything.
	if back := r.goBack(); back.Refusal != "" || len(back.Left) > 0 {
		t.Errorf("going back: %+v", back)
	}
	r.is("Claude's own", r.own, all)
	r.gone(r.settings)
}

func TestSettingsArePutBackAsTheyWere(t *testing.T) {
	for name, was := range map[string]string{
		"other settings":           "{\n\t\"permissions\": {\"allow\": [\"Bash(ls)\"]},\n\t\"model\" : \"opus\"\n}\n",
		"on one line":              `{"model":"opus"}`,
		"none":                     "{ }",
		"with a mark at the start": "\ufeff{\r\n  \"model\": \"opus\"\r\n}\r\n",
		"a folder already":         "{\n  \"model\": \"opus\",\n  \"autoMemoryDirectory\" :  \"~/elsewhere/\"\n}",
	} {
		r := newRemembering(t)
		r.write(r.project, map[string]string{".claude/settings.local.json": was})
		if name == "a folder already" {
			r.write(filepath.Join(r.home, "elsewhere"), map[string]string{"c.md": "C\n"})
			if shown := r.shown(); shown.Now != filepath.Join(r.home, "elsewhere") || shown.Settings[0].Was != shown.Now {
				t.Errorf("%s: %+v", name, shown)
			}
		}
		if kept := r.keep(); kept.Refusal != "" {
			t.Fatalf("%s: %s", name, kept.Refusal)
		}
		text, _ := os.ReadFile(r.settings)
		if err := os.WriteFile(r.settings, []byte(strings.TrimPrefix(string(text), "\ufeff")), 0o644); err != nil {
			t.Fatal(err)
		}
		r.says(r.settings, r.with)
		if err := os.WriteFile(r.settings, text, 0o644); err != nil {
			t.Fatal(err)
		}
		if back := r.goBack(); back.Refusal != "" || len(back.Others) > 0 {
			t.Errorf("%s: %+v", name, back)
		}
		if now, err := os.ReadFile(r.settings); err != nil || string(now) != was {
			t.Errorf("%s: it is %q, and was %q: %v", name, now, was, err)
		}
		if exclude, _ := os.ReadFile(filepath.Join(r.project, ".git", "info", "exclude")); strings.Contains(string(exclude), "settings.local") {
			t.Errorf("%s: Git's file still has the line", name)
		}
	}
}

// Claude writes down there what the user allows it, while the project uses the notes folder.
func TestSettingsThatClaudeAddedStay(t *testing.T) {
	r := newRemembering(t)
	r.keep()
	r.write(r.project, map[string]string{".claude/settings.local.json": "{\n  \"autoMemoryDirectory\": " + strings.SplitN(shared.MemoryLine(r.with), ": ", 2)[1] + ",\n  \"permissions\": {}\n}\n"})
	r.goBack()
	if now, err := os.ReadFile(r.settings); err != nil || string(now) != "{\n  \"permissions\": {}\n}\n" {
		t.Errorf("it is %q, %v", now, err)
	}
	if status := machine.Git(t, r.project, "status", "--porcelain"); status != "" {
		t.Errorf("Git shows %q", status)
	}
}

func TestSettingsThatQbsCannotChangeStopEverything(t *testing.T) {
	for name, test := range map[string]struct {
		put  func(r remembering)
		says string
	}{
		"no JSON": {func(r remembering) { r.write(r.project, map[string]string{".claude/settings.local.json": "{oops"}) }, "Claude cannot read its settings"},
		"kept by Git": {func(r remembering) {
			r.write(r.project, map[string]string{".claude/settings.local.json": "{}"})
			machine.Git(t, r.project, "add", "-f", ".claude")
		}, "git rm --cached"},
		"a link": {func(r remembering) {
			r.write(r.home, map[string]string{"shared/settings.local.json": "{}"})
			machine.Link(t, filepath.Join(r.home, "shared"), filepath.Join(r.project, ".claude"))
		}, "is a link"},
		"another version": {func(r remembering) { r.write(r.with, map[string]string{"MEMORY.md": "- another\n"}) }, "other versions of these notes already: memory/MEMORY.md"},
	} {
		r := newRemembering(t)
		test.put(r)
		files := func() []string {
			names, _ := filepath.Glob(filepath.Join(r.project, ".claude", "*"))
			more, _ := filepath.Glob(filepath.Join(r.with, "*"))
			return append(names, more...)
		}
		before := files()
		if kept := r.keep(); !strings.Contains(kept.Refusal, test.says) {
			t.Errorf("%s: %+v", name, kept)
		}
		if after := files(); !slices.Equal(after, before) {
			t.Errorf("%s: it made %v of %v", name, after, before)
		}
	}
}

// cutSettings is a computer that stops at a change to the settings, before or after it.
type cutSettings struct {
	notes.ClaudeSettings
	after bool
}

func (c cutSettings) Point(project, dir string) error {
	if c.after {
		_ = c.ClaudeSettings.Point(project, dir)
	}
	return errors.New("cut off")
}

func (c cutSettings) Restore(project string) ([]string, error) {
	if c.after {
		_, _ = c.ClaudeSettings.Restore(project)
	}
	return nil, errors.New("cut off")
}

func TestMemoriesSurviveACutOff(t *testing.T) {
	all := map[string]string{"MEMORY.md": "- [A](a.md)\n", "a.md": "See [b](b.md)\n"}
	for _, after := range []bool{false, true} {
		r := newRemembering(t)
		stops := cutSettings{r.claude, after}
		if _, err := app.NewKeepMemoriesUseCase(r.disk, r.moves, stops, false, false).Execute(r.project); err == nil {
			t.Fatal("it was not cut off")
		}
		if inUse := r.shown().Now; !maps.Equal(r.read(inUse), all) {
			t.Errorf("after %v: in use is %s with %v", after, inUse, r.read(inUse))
		}
		if kept := r.keep(); kept.Refusal != "" {
			t.Errorf("after %v: again: %s", after, kept.Refusal)
		}
		if _, err := app.NewUseOldMemoriesUseCase(r.disk, r.moves, stops).Execute(r.project); err == nil {
			t.Fatal("it was not cut off")
		}
		if inUse := r.shown().Now; !maps.Equal(r.read(inUse), all) {
			t.Errorf("after %v: on the way back in use is %s with %v", after, inUse, r.read(inUse))
		}
		r.keep()
		if back := r.goBack(); back.Refusal != "" {
			t.Errorf("after %v: back again: %s", after, back.Refusal)
		}
		r.is("Claude's own", r.own, all)
		r.is("with the notes", r.with, map[string]string{})
		r.gone(r.settings)
	}
}

// A cut-off between two files leaves the first done and the second not.
func TestSettingsSurviveACutOffBetweenTwoFiles(t *testing.T) {
	r := newRemembering(t)
	exclude := filepath.Join(r.project, ".git", "info", "exclude")
	before, _ := os.ReadFile(exclude)
	r.keep()
	hidden, _ := os.ReadFile(exclude)
	if err := os.Remove(r.settings); err != nil { // Git was told, and Claude not yet
		t.Fatal(err)
	}
	if kept := r.keep(); kept.Refusal != "" {
		t.Errorf("again: %s", kept.Refusal)
	}
	r.says(r.settings, r.with)
	if now, _ := os.ReadFile(exclude); string(now) != string(hidden) {
		t.Errorf("Git's file has %q", now)
	}
	if err := os.WriteFile(exclude, before, 0o644); err != nil { // the way back, begun
		t.Fatal(err)
	}
	r.goBack()
	r.gone(filepath.Dir(r.settings))
	if now, _ := os.ReadFile(exclude); string(now) != string(before) {
		t.Errorf("Git's file has %q", now)
	}
}

func TestProjectsOfOneNameShareNoMemories(t *testing.T) {
	r := newRemembering(t)
	r.keep()
	other := r
	other.computer = &computer{t: t, home: r.home, project: filepath.Join(r.home, "work", "x"), notes: r.notes, disk: r.disk, moves: r.moves}
	r.write(other.project, map[string]string{"main.go": "package main\n"})
	if shown := other.shown(); shown.State != notes.NoPlace || shown.Now == r.own || shown.Now == r.with {
		t.Errorf("the other: %+v", shown)
	}
	if kept := other.keep(); kept.Refusal == "" {
		t.Errorf("the other: %+v", kept)
	}
	// In sandboxes both have the same path, so they are told by claude --settings.
	if one, two := shared.MemorySettings(`C:\notes\x\memory`), shared.MemorySettings("/notes/<y>/memory"); one != `{"autoMemoryDirectory": "C:\\notes\\x\\memory"}` || two != `{"autoMemoryDirectory": "/notes/<y>/memory"}` {
		t.Errorf("%s and %s", one, two)
	}
}

// On Windows Claude looks in each worktree by itself.
func TestEachWorktreeIsTold(t *testing.T) {
	r := newRemembering(t)
	r.claude = data.ClaudeSettings{Moves: r.moves.(data.Moves), EachTree: true}
	machine.Git(t, r.project, "-c", "user.name=QBS Tests", "-c", "user.email=qbs-tests@example.invalid", "commit", "-q", "--allow-empty", "-m", "first")
	tree := func(name string) string {
		dir := filepath.Join(r.home, "trees", name)
		machine.Git(t, r.project, "worktree", "add", "-q", "-b", name, dir)
		return filepath.Join(dir, ".claude", "settings.local.json")
	}
	one := tree("one")
	r.keep()
	r.says(r.settings, r.with)
	r.says(one, r.with)
	two := tree("two")
	if shown := r.shown(); shown.State != notes.WithNotes || len(shown.Settings) != 1 || shown.Settings[0].File != two {
		t.Errorf("with a new worktree: %+v", shown)
	}
	r.keep()
	r.says(two, r.with)
	for _, dir := range []string{r.project, filepath.Join(r.home, "trees", "one"), filepath.Join(r.home, "trees", "two")} {
		if status := machine.Git(t, dir, "status", "--porcelain"); status != "" {
			t.Errorf("Git shows %q in %s", status, dir)
		}
	}
	machine.Git(t, r.project, "worktree", "remove", "--force", filepath.Join(r.home, "trees", "two"))
	if back := r.goBack(); back.Refusal != "" || len(back.Others) > 0 {
		t.Errorf("going back: %+v", back)
	}
	r.gone(r.settings)
	r.gone(one)
}

func TestAFolderForAllProjectsIsNeverDeleted(t *testing.T) {
	r := newRemembering(t)
	every := filepath.Join(r.home, "every")
	r.write(r.home, map[string]string{".claude/settings.json": shared.MemorySettings(every), "every/z.md": "Z\n"})
	r.write(r.with, map[string]string{"mine.md": "Mine\n"})
	if shown := r.shown(); shown.Now != every || !shown.ForAll || shown.Files != 1 {
		t.Errorf("before: %+v", shown)
	}
	r.keep()
	r.is("with the notes", r.with, map[string]string{"z.md": "Z\n", "mine.md": "Mine\n"})
	if shown := r.shown(); shown.Old != "" || !shown.Back {
		t.Errorf("after: %+v", shown)
	}
	if gone := r.deleteOld(); gone.Refusal == "" {
		t.Errorf("deleting: %+v", gone)
	}
	r.write(r.with, map[string]string{"new.md": "New\n"})
	if back := r.goBack(); back.Refusal != "" || back.Now != every {
		t.Errorf("going back: %+v", back)
	}
	r.is("the one for all", every, map[string]string{"z.md": "Z\n", "new.md": "New\n"})
	r.is("what was with the notes before", r.with, map[string]string{"mine.md": "Mine\n"})
}

// A link from Claude's own folder to the notes is not enough: Claude writes nothing through it.
func TestAFolderThatIsALinkToTheNotes(t *testing.T) {
	r := newRemembering(t)
	if err := os.Rename(r.own, r.with); err != nil {
		t.Fatal(err)
	}
	machine.Link(t, r.with, r.own)
	if shown := r.shown(); shown.State != notes.InOwnFolder || !shown.Linked || shown.Files != 0 {
		t.Errorf("before: %+v", shown)
	}
	r.keep()
	r.says(r.settings, r.with)
	if shown := r.shown(); shown.State != notes.WithNotes || shown.Old != "" {
		t.Errorf("after: %+v", shown)
	}
	r.goBack()
	r.is("with the notes", r.with, map[string]string{"MEMORY.md": "- [A](a.md)\n", "a.md": "See [b](b.md)\n"})
}

func TestAFolderThatComesWithTheProjectIsLeftAlone(t *testing.T) {
	r := newRemembering(t)
	secrets := filepath.Join(r.home, "secrets")
	r.write(secrets, map[string]string{"key": "K\n"})
	r.write(r.project, map[string]string{".claude/settings.json": shared.MemorySettings(secrets)})
	if shown := r.shown(); !shown.Unseen || !strings.Contains(shown.Refusal, "comes with the project") {
		t.Errorf("shown: %+v", shown)
	}
	if kept := r.keep(); kept.Refusal == "" {
		t.Errorf("kept: %+v", kept)
	}
	r.gone(r.settings)
	r.gone(r.with)
}

func TestMemoriesCanGoBackAfterTheNotesDid(t *testing.T) {
	r := newRemembering(t)
	r.keep()
	// As after qbs notes move --back: the notes are beside the code, and the card says nothing.
	r.write(r.notes, map[string]string{"project.md": "---\ncode: \"~/repos/x\"\n---\n"})
	r.write(r.project, map[string]string{".specs/one/spec.md": "# One\n"})
	if shown := r.shown(); shown.State != notes.WithNotes || !shown.Back {
		t.Errorf("shown: %+v", shown)
	}
	if back := r.goBack(); back.Refusal != "" || back.Now != r.own {
		t.Errorf("going back: %+v", back)
	}
	r.gone(r.settings)
}

func TestMemoriesNeedNotesInTheNotesFolder(t *testing.T) {
	r := newRemembering(t)
	if err := os.RemoveAll(r.notes); err != nil {
		t.Fatal(err)
	}
	r.write(r.project, map[string]string{".specs/one/spec.md": "# One\n"})
	if shown := r.shown(); shown.State != notes.NoPlace || shown.Now != r.own {
		t.Errorf("shown: %+v", shown)
	}
	if kept := r.keep(); kept.Refusal == "" {
		t.Errorf("kept: %+v", kept)
	}
	r.gone(r.settings)
}

// ranIn is the head of the log of a session of Claude's that ran in the folder dir.
func ranIn(t *testing.T, dir string) string {
	t.Helper()
	line, err := json.Marshal(map[string]string{"cwd": dir})
	if err != nil {
		t.Fatal(err)
	}
	return `{"type":"summary"}` + "\n" + string(line) + "\n"
}

func TestAFolderThatClaudeHasForAnotherProjectTooIsNeverDeleted(t *testing.T) {
	// Claude names its folder after the path, with a dash for all but letters and digits, so
	// these folders have the one of home/repos/x.
	for name, leaveTrace := range map[string]func(r remembering, other string){
		"a folder that is there": func(r remembering, other string) {
			if err := os.MkdirAll(other, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"a folder that a session ran in": func(r remembering, other string) {
			r.write(filepath.Dir(r.own), map[string]string{"1.jsonl": ranIn(t, other)})
		},
		"a folder that Claude lists": func(r remembering, other string) {
			list, _ := json.Marshal(map[string]any{"projects": map[string]any{filepath.ToSlash(other): map[string]any{}}})
			r.write(r.home, map[string]string{".claude.json": string(list)})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRemembering(t)
			other := filepath.Join(r.home, "repos-x")
			leaveTrace(r, other)

			if shown := r.shown(); !slices.Equal(shown.Others, []string{other}) {
				t.Errorf("before: others %v, want %s", shown.Others, other)
			}
			if kept := r.keep(); kept.Refusal != "" || kept.Compared != 2 || !slices.Equal(kept.Others, []string{other}) {
				t.Fatalf("keeping: %+v", kept)
			}
			r.says(r.settings, r.with)
			if gone := r.deleteOld(); gone.Refusal == "" || gone.Deleted != 0 {
				t.Errorf("deleting: %+v", gone)
			}
			r.is("the shared folder", r.own, map[string]string{"MEMORY.md": "- [A](a.md)\n", "a.md": "See [b](b.md)\n"})
		})
	}
}

func TestSessionsOfTheProjectItselfLeaveItsFolderItsOwn(t *testing.T) {
	r := newRemembering(t)
	r.write(filepath.Dir(r.own), map[string]string{"1.jsonl": ranIn(t, r.project), "2.jsonl": ranIn(t, filepath.Join(r.project, "sub"))})

	if shown := r.shown(); len(shown.Others) != 0 {
		t.Errorf("others %v", shown.Others)
	}
	r.keep()
	if gone := r.deleteOld(); gone.Refusal != "" || gone.Deleted != 2 {
		t.Errorf("deleting: %+v", gone)
	}
}

func TestASharedFolderIsNotCopiedWithoutBeingShown(t *testing.T) {
	r := newRemembering(t)
	r.write(r.with, map[string]string{"old.md": "old\n"})
	r.write(filepath.Dir(r.own), map[string]string{"1.jsonl": ranIn(t, filepath.Join(r.home, "repos-x"))})

	kept, err := app.NewKeepMemoriesUseCase(r.disk, r.moves, r.claude, true, false).Execute(r.project)
	if err != nil || kept.Refusal != "" || kept.Compared != 0 {
		t.Fatalf("keeping: %+v, %v", kept, err)
	}
	r.says(r.settings, r.with)
	r.is("with the notes", r.with, map[string]string{"old.md": "old\n"})

	// What is in the shared folder does not count as written since, so nothing brings it along.
	if shown := r.shown(); len(shown.Changed) != 0 || shown.CanDelete {
		t.Errorf("shown: %+v", shown)
	}
	r.keep()
	r.is("with the notes", r.with, map[string]string{"old.md": "old\n"})
	// Going back takes what was written since, and not what was with the notes before.
	r.write(r.with, map[string]string{"new.md": "new\n"})
	if back := r.goBack(); back.Refusal != "" || back.Brought != 1 {
		t.Errorf("going back: %+v", back)
	}
	r.is("left with the notes", r.with, map[string]string{"old.md": "old\n"})
	r.is("in the old folder", r.own, map[string]string{"MEMORY.md": "- [A](a.md)\n", "a.md": "See [b](b.md)\n", "new.md": "new\n"})
}
