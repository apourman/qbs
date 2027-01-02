package data_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	files "github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// kept is a project called shop, with notes beside its code, and the versions of them.
type kept struct {
	*testing.T
	dir, versions string
}

func keeps(t *testing.T) kept {
	return kept{t, filepath.Join(t.TempDir(), "shop"), filepath.Join(t.TempDir(), "versions")}
}

func (k kept) find(project string) (shared.Notes, error) {
	found := shared.Notes{Folders: map[string]shared.NoteFolder{}}
	for _, name := range append([]string{shared.Memory}, shared.NoteFolders...) {
		path := filepath.Join(project, "."+name)
		info, err := os.Stat(path)
		found.Folders[name] = shared.NoteFolder{Path: path, There: err == nil && info.IsDir()}
	}
	return found, nil
}

type finder func(project string) (shared.Notes, error)

func (f finder) Execute(project string) (shared.Notes, error) { return f(project) }

// disk has the notes folder beside the projects' one.
func (k kept) disk() files.Disk {
	return files.Disk{NotesFolders: func() ([]string, error) { return []string{k.versions + "-of"}, nil }}
}

// open is another qbs that knows nothing yet.
func (k kept) open() *files.Histories {
	return &files.Histories{Dir: k.versions, Folder: filepath.Dir(k.dir), FindNotes: finder(k.find), Disk: k.disk()}
}

func (k kept) history(of *files.Histories) *files.History {
	k.Helper()
	history, err := of.Of("shop")
	if err != nil {
		k.Fatal(err)
	}
	return history
}

func (k kept) write(path, text string) {
	k.Helper()
	path = filepath.Join(k.dir, "."+filepath.FromSlash(path))
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		k.Fatal(err)
	}
}

func (k kept) remove(path string) {
	k.Helper()
	if err := os.RemoveAll(filepath.Join(k.dir, "."+filepath.FromSlash(path))); err != nil {
		k.Fatal(err)
	}
}

func (k kept) all(history *files.History) []notes.Large {
	k.Helper()
	large, err := history.KeepAll()
	if err != nil {
		k.Fatal(err)
	}
	return large
}

// was is what the note at path was, the latest first, as its texts or "gone".
func (k kept) was(history *files.History, path string) []string {
	k.Helper()
	list, err := history.Of(path)
	if err != nil {
		k.Fatal(err)
	}
	texts := []string{}
	for _, past := range list {
		if past.ID == "" {
			texts = append(texts, "gone")
			continue
		}
		text, err := history.Read(past.ID)
		if err != nil {
			k.Fatal(err)
		}
		if notes.PastID(text) != past.ID || time.Since(past.At) > time.Minute {
			k.Errorf("%q has the name %s and the time %v", text, past.ID, past.At)
		}
		texts = append(texts, string(text))
	}
	return texts
}

func (k kept) deleted(history *files.History) []string {
	k.Helper()
	list, err := history.Deleted()
	if err != nil {
		k.Fatal(err)
	}
	paths := []string{}
	for _, note := range list {
		text, err := history.Read(note.ID)
		if err != nil {
			k.Fatal(err)
		}
		paths = append(paths, note.Path+"="+string(text))
	}
	return paths
}

func (k kept) same(what string, got []string, want ...string) {
	k.Helper()
	if !slices.Equal(got, want) {
		k.Errorf("%s: %q, not %q", what, got, want)
	}
}

func TestEveryChangeOfANoteIsKeptWhoeverMakesIt(t *testing.T) {
	k := keeps(t)
	// A name that Git could misread. Windows allows no quote mark in a name.
	odd := "research/a \"b\" [1].md"
	if runtime.GOOS == "windows" {
		odd = "research/a 'b' [1].md"
	}
	k.write(odd, "one")
	k.write("backlog/items/001-x.md", "item")
	k.write("memory/m.md", "remembered")
	h := k.history(k.open())
	k.all(h)
	k.write(odd, "two") // the same size, at once
	k.all(h)
	k.all(h)
	k.same("a changed note", k.was(h, odd), "two", "one")
	k.same("an unchanged item", k.was(h, "backlog/items/001-x.md"), "item")
	k.same("a memory", k.was(h, "memory/m.md"), "remembered")
	k.remove(odd)
	k.all(h)
	k.write(odd, "three")
	k.all(h)
	k.same("a note that was gone", k.was(h, odd), "three", "gone", "two", "one")
	k.same("nothing is gone now", k.deleted(h))
}

func TestANoteWithANewNameKeepsItsVersions(t *testing.T) {
	k := keeps(t)
	text := strings.Repeat("a line that stays\n", 9)
	k.write("specs/a/spec.md", text)
	h := k.history(k.open())
	k.all(h)
	folders, _ := k.find(k.dir)
	changed := files.KeptFiles{Files: files.Files{Folders: folders.Folders, Writing: new(nothing)}, History: h}
	if err := changed.Move("specs/a/spec.md", "specs/b/spec.md"); err != nil {
		t.Fatal(err)
	}
	if err := changed.Write("specs/b/spec.md", []byte(text+"new\n"), notes.Version([]byte(text))); err != nil {
		t.Fatal(err)
	}
	k.same("the new name", k.was(h, "specs/b/spec.md"), text+"new\n", text)
	if list, _ := h.Of("specs/b/spec.md"); list[1].Path != "specs/a/spec.md" {
		t.Errorf("it was called %s", list[1].Path)
	}
	k.same("the old name is not deleted", k.deleted(h))
	// A copy is another note.
	k.write("specs/c/spec.md", text+"new\n")
	k.all(h)
	k.same("a copy", k.was(h, "specs/c/spec.md"), text+"new\n")
	if err := changed.Delete("specs/b/spec.md", notes.Version([]byte(text+"new\n"))); err != nil {
		t.Fatal(err)
	}
	k.same("a deleted note", k.deleted(h), "specs/b/spec.md="+text+"new\n")
}

type nothing struct{}

func (nothing) Lock()   {}
func (nothing) Unlock() {}

func TestNotesThatAreAllGoneCanBeFound(t *testing.T) {
	k := keeps(t)
	k.write("artifacts/huge.md", strings.Repeat("words ", 800_000))
	of := k.open()
	k.all(k.history(of))
	if kept, err := of.Kept(); err != nil || len(kept) > 0 {
		t.Errorf("%q %v", kept, err)
	}
	k.remove("artifacts")
	k.write("research/a.md", "one")
	k.write("specs/a/spec.md", "two")
	k.all(k.history(of))
	k.remove("research")
	k.remove("specs")
	of = k.open()
	if kept, err := of.Kept(); err != nil || !slices.Equal(kept, []string{"shop"}) {
		t.Errorf("%q %v", kept, err)
	}
	if all, err := of.All(); err != nil || len(all) != 2 { // that of no project too
		t.Errorf("%d %v", len(all), err)
	}
	h := k.history(of)
	k.all(h)
	k.same("both", k.deleted(h), "research/a.md=one", "specs/a/spec.md=two")
	for _, name := range []string{"..", "none", "shop/.research", ""} {
		if _, err := of.Of(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestTwoQbsKeepVersionsOfOneProject(t *testing.T) {
	k := keeps(t)
	k.write("research/a.md", "one")
	one, two := k.history(k.open()), k.history(k.open())
	k.all(one)
	k.all(two)
	k.write("research/a.md", "two!")
	k.all(two)
	k.write("research/a.md", "three")
	k.all(one)
	k.all(two)
	k.same("each version once", k.was(two, "research/a.md"), "three", "two!", "one")
	// At once, each on what it knew.
	for i := range 5 {
		k.write("research/a.md", fmt.Sprint("at once ", i))
		done := make(chan error)
		for _, h := range []*files.History{one, two} {
			go func() { _, err := h.KeepAll(); done <- err }()
		}
		if err := errors.Join(<-done, <-done); err != nil {
			t.Error(err)
		}
	}
	if got := k.was(one, "research/a.md"); len(got) != 8 {
		t.Errorf("%q", got)
	}
}

func TestBigFilesHaveNoVersions(t *testing.T) {
	k := keeps(t)
	noise := func(size int) string { return "\xff" + strings.Repeat("\x01", size-1) }
	k.write("artifacts/page.html", strings.Repeat("words ", 400_000)) // 2.4 MB of text
	k.write("artifacts/small.png", noise(1<<20))
	k.write("artifacts/big.png", noise(1<<20+1))
	k.write("artifacts/huge.md", strings.Repeat("words ", 800_000))
	k.write("research/a.md", "one")
	h := k.history(k.open())
	for range 2 {
		large := k.all(h)
		if len(large) != 2 || large[0] != (notes.Large{Path: "artifacts/big.png", Size: 1<<20 + 1}) || large[1].Path != "artifacts/huge.md" {
			t.Errorf("%v", large)
		}
	}
	if _, err := h.Keep("artifacts/big.png"); !errors.Is(err, notes.ErrTooBig) {
		t.Error(err)
	}
	if id, err := h.Keep("artifacts/small.png"); err != nil || id != notes.PastID([]byte(noise(1<<20))) {
		t.Error(id, err)
	}
	// What it was before stays when it grows.
	k.write("research/a.md", strings.Repeat("words ", 800_000))
	k.all(h)
	k.same("a note that grew", k.was(h, "research/a.md"), "one")
	k.same("nothing is deleted", k.deleted(h))
}

// A clock that runs ahead, such as that of a network disk, must not keep a look going for ever.
func TestFilesFromTheFutureAreKeptOnce(t *testing.T) {
	k := keeps(t)
	later := time.Now().Add(time.Hour)
	for i := range 12 {
		name := fmt.Sprintf("research/%d.md", i)
		k.write(name, fmt.Sprint(i)+strings.Repeat("words ", 600_000)) // 43 MB in all
		if err := os.Chtimes(filepath.Join(k.dir, "."+filepath.FromSlash(name)), later, later); err != nil {
			t.Fatal(err)
		}
	}
	h := k.history(k.open())
	k.all(h)
	if list, err := h.Of("research/9.md"); err != nil || len(list) != 1 {
		t.Error(list, err)
	}
}

// Where case makes no difference, as on Windows, the old name is still found.
func TestANewCaseLeavesNoDeletedNote(t *testing.T) {
	k := keeps(t)
	k.write("research/a.md", "one")
	h := k.history(k.open())
	k.all(h)
	folders, _ := k.find(k.dir)
	changed := files.KeptFiles{Files: files.Files{Folders: folders.Folders, Writing: new(nothing)}, History: h}
	if err := changed.Move("research/a.md", "research/A.md"); err != nil {
		t.Fatal(err)
	}
	k.all(h)
	k.same("nothing is deleted", k.deleted(h))
	k.same("the new name", k.was(h, "research/A.md"), "one")
}

func TestWhatIsNoNoteIsLeftOut(t *testing.T) {
	k := keeps(t)
	// git~1 goes first: on Windows it is also the short name of a .git that is there.
	for _, name := range []string{"git~1", ".git/config", ".GIT/config", ".git\u200b/x", "node_modules/a.md", ".qbs-x", ".gitmodules"} {
		k.write("research/"+name, "x")
	}
	k.write("research/a.md", "one")
	k.write("secret.md", "not a note")
	if err := os.Symlink(filepath.Join(k.dir, ".secret.md"), filepath.Join(k.dir, ".research", "link.md")); err != nil {
		t.Log("no links here: ", err)
	}
	h := k.history(k.open())
	k.all(h)
	k.remove("research")
	k.all(h)
	k.same("only the note", k.deleted(h), "research/a.md=one")
}

// The notes folder may be a repository of the user's own, and their Git may have settings.
func TestARepositoryAroundTheNotesStaysAsItIs(t *testing.T) {
	k := keeps(t)
	k.write("research/a.md", "one\r\n")
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", filepath.Join(k.dir, ".research"), "-c", "user.name=a", "-c", "user.email=a@b"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(string(out), err)
		}
		return string(out)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "theirs")
	hooks := t.TempDir()
	if err := os.WriteFile(filepath.Join(hooks, "reference-transaction"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(settings, []byte("[core]\n\tautocrlf = true\n\thooksPath = "+filepath.ToSlash(hooks)+"\n[init]\n\tdefaultObjectFormat = sha256\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := git("status", "--porcelain") + git("log", "--format=%H")
	t.Setenv("GIT_CONFIG_GLOBAL", settings)
	t.Setenv("GIT_DIR", filepath.Join(k.dir, ".research", ".git"))
	h := k.history(k.open())
	k.all(h)
	k.same("the note as it is", k.was(h, "research/a.md"), "one\r\n")
	os.Unsetenv("GIT_DIR")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	if after := git("status", "--porcelain") + git("log", "--format=%H"); after != before {
		t.Errorf("%s\nis now\n%s", before, after)
	}
}

func TestWhatChangedBetweenTwoVersionsIsShown(t *testing.T) {
	k := keeps(t)
	far := strings.Repeat("the same\n\n", 9)
	k.write("research/a.md", "# Title\n\nOne two three.\n"+far+"~\nend\n")
	h := k.history(k.open())
	was, _ := h.Keep("research/a.md")
	k.write("research/a.md", "# Title\n\nOne 2 three.\n"+far+"~\nend\nmore\n")
	is, _ := h.Keep("research/a.md")
	changes, err := h.Compare(was, is)
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	for _, change := range changes {
		fmt.Fprintf(&got, "%s:%s|", change.Kind, change.Text)
	}
	want := "same:# Title\n\nOne |removed:two|added:2|same: three.\nthe same\n\nthe same\n|skipped:|same:\n~\nend\n|added:more|same:\n|"
	if got.String() != want {
		t.Errorf("%q\nnot\n%q", got.String(), want)
	}
	if _, err := h.Compare("--output=x", is); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if _, err := h.Read(strings.Repeat("0", 40)); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if err := h.Tidy(); err != nil {
		t.Error(err)
	}
}

func TestWithoutGitThereAreNoVersionsAndNotesStillChange(t *testing.T) {
	k := keeps(t)
	k.write("research/a.md", "one")
	h := k.history(k.open())
	t.Setenv("PATH", t.TempDir())
	if _, err := h.KeepAll(); err == nil || !strings.Contains(err.Error(), "git is not installed") {
		t.Error(err)
	}
	folders, _ := k.find(k.dir)
	changed := files.KeptFiles{Files: files.Files{Folders: folders.Folders, Writing: new(nothing)}, History: h}
	if err := changed.Write("research/a.md", []byte("two"), notes.Version([]byte("one"))); err != nil {
		t.Error(err)
	}
	if text, _ := changed.Read("research/a.md"); string(text) != "two" {
		t.Errorf("%s", text)
	}
}

func TestLooseNotesHaveVersionsAndNothingElseOfTheirFolderDoes(t *testing.T) {
	k := keeps(t)
	folder := k.versions + "-of"
	put := func(path, text string) {
		t.Helper()
		path = filepath.Join(folder, filepath.FromSlash(path))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	loose := func() *files.History {
		t.Helper()
		h, err := k.open().Loose()
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	h := loose()
	k.all(h) // before there is a notes folder
	if made, _ := filepath.Glob(filepath.Join(k.versions, "*")); len(made) > 0 {
		t.Errorf("made %q for no notes", made)
	}
	for path, text := range map[string]string{
		"idea.md": "one", "Ideas/deep/page.html": "page", "Saving status.md": "report", "keys.txt": "secret", "Ideas/a.png": "p",
		".obsidian/x.md": "x", "app/project.md": "card", "app/research/a.md": "of a project", "other/specs/b.md": "of another",
	} {
		put(path, text)
	}
	k.all(h)
	put("idea.md", "two")
	k.all(h)
	k.same("a note", k.was(h, "loose/idea.md"), "two", "one")
	if id, err := h.Keep("loose/app/research/a.md"); id != "" || err != nil {
		t.Errorf("a note of a project: %q %v", id, err)
	}
	// Another qbs finds what this one kept.
	h = loose()
	put("Ideas/deep/project.md", "a card below the top makes no project")
	if err := errors.Join(os.Remove(filepath.Join(folder, "idea.md")), os.RemoveAll(filepath.Join(folder, "app"))); err != nil {
		t.Fatal(err)
	}
	k.all(h)
	k.same("deleted", k.deleted(h), "loose/idea.md=two")

	// A folder that becomes a project's keeps its notes, so they are not deleted.
	put("Ideas/project.md", "card")
	k.all(h)
	k.same("still deleted", k.deleted(h), "loose/idea.md=two")
	if err := os.Remove(filepath.Join(folder, "Ideas", "deep", "page.html")); err != nil {
		t.Fatal(err)
	}
	k.all(h)
	loosened, err := k.disk().LooseFiles(new(nothing))
	if err != nil {
		t.Fatal(err)
	}
	bringBack := app.NewBringBackNoteUseCase(files.KeptFiles{Files: loosened, History: h}, h)
	list, err := h.Deleted()
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	for _, note := range list {
		want := notes.Refusal("")
		if note.Path != "loose/idea.md" {
			want = notes.NoWayBack
		}
		if brought, err := bringBack.Execute(app.BringBackNoteInput{Path: note.Path, Version: note.ID}); err != nil || brought.Refusal != want {
			t.Errorf("%s: %+v %v", note.Path, brought, err)
		}
	}
	if text, _ := os.ReadFile(filepath.Join(folder, "idea.md")); string(text) != "two" {
		t.Errorf("%q", text)
	}
}

// project is another one in the folder of k, with one note.
func (k kept) project(name, text string, git bool) kept {
	k.Helper()
	other := kept{k.T, filepath.Join(filepath.Dir(k.dir), name), k.versions}
	other.write("research/a.md", text)
	other.write("artifacts/index.md", "the same list")
	if git {
		if err := os.MkdirAll(filepath.Join(other.dir, ".git"), 0o755); err != nil {
			k.Fatal(err)
		}
	}
	return other
}

// named is the History of the project called name, for a qbs that starts now.
func (k kept) named(name string) *files.History {
	k.Helper()
	history, err := k.open().Of(name)
	if err != nil {
		k.Fatal(err)
	}
	k.all(history)
	return history
}

func (k kept) rename(from, to string) {
	k.Helper()
	if err := os.Rename(from, to); err != nil {
		k.Fatal(err)
	}
}

func TestVersionsFollowARenamedProjectAndNoOtherGetsThem(t *testing.T) {
	for _, git := range []bool{true, false} {
		t.Run(fmt.Sprint("a repository: ", git), func(t *testing.T) {
			k := keeps(t)
			shop := k.project("shop", "one", git)
			shop.write("specs/x/spec.md", "gone soon")
			k.named("shop")
			shop.remove("specs/x/spec.md")
			shop.write("research/a.md", "two")
			k.named("shop")

			// While no qbs runs, it gets another name and a note changes, and another project
			// gets its old name.
			store := kept{t, filepath.Join(filepath.Dir(k.dir), "store"), k.versions}
			k.rename(shop.dir, store.dir)
			store.write("research/a.md", "three")
			k.project("shop", "of another", git)
			k.same("the other project", k.was(k.named("shop"), "research/a.md"), "of another")
			h := k.named("store")
			k.same("the renamed one", k.was(h, "research/a.md"), "three", "two", "one")
			k.same("what it deleted", k.deleted(h), "specs/x/spec.md=gone soon")
			k.same("the other project still", k.was(k.named("shop"), "research/a.md"), "of another")

			// A copy is a project of its own, and the first one stays what it was.
			if err := os.CopyFS(filepath.Join(filepath.Dir(k.dir), "copy"), os.DirFS(store.dir)); err != nil {
				t.Fatal(err)
			}
			k.same("a copy", k.was(k.named("copy"), "research/a.md"), "three")
			k.same("a copy, later", k.was(k.named("copy"), "research/a.md"), "three")
			k.same("the one it was copied from", k.was(k.named("store"), "research/a.md"), "three", "two", "one")

			// It moves out of sight, and then a new project takes its name.
			k.rename(store.dir, filepath.Join(t.TempDir(), "store"))
			k.project("store", "of a third", git)
			k.same("the third project", k.was(k.named("store"), "research/a.md"), "of a third")
		})
	}
}

func TestAProjectThatIsClonedAgainKeepsItsVersions(t *testing.T) {
	k := keeps(t)
	shop := k.project("shop", "one", true)
	shop.write("research/b.md", "the same")
	k.named("shop")
	shop.write("research/a.md", "two")
	if err := os.RemoveAll(filepath.Join(shop.dir, ".git")); err != nil {
		t.Fatal(err)
	}
	k.same("once its mark is gone", k.was(k.named("shop"), "research/a.md"), "two", "one")
	// Then it is marked again, so every note may change.
	shop.write("research/a.md", "three")
	shop.write("research/b.md", "another")
	k.same("afterwards", k.was(k.named("shop"), "research/a.md"), "three", "two", "one")
}

// The Git folder of a linked worktree is elsewhere, so it has no mark.
func TestALinkedWorktreeKeepsItsVersionsInItsPlace(t *testing.T) {
	k := keeps(t)
	shop := k.project("shop", "one", false)
	if err := os.WriteFile(filepath.Join(shop.dir, ".git"), []byte("gitdir: elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	k.named("shop")
	shop.write("research/a.md", "two")
	k.same("its versions", k.was(k.named("shop"), "research/a.md"), "two", "one")
}

func TestLooseNotesKeepTheirVersionsWhenTheirFolderIsRenamed(t *testing.T) {
	k := keeps(t)
	folder := filepath.Join(t.TempDir(), "vault")
	loose := func(text string) *files.History {
		t.Helper()
		if err := errors.Join(os.MkdirAll(folder, 0o755), os.WriteFile(filepath.Join(folder, "idea.md"), []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
		h, err := (&files.Histories{Dir: k.versions, Folder: filepath.Dir(k.dir), Disk: files.Disk{NotesFolders: func() ([]string, error) { return []string{folder}, nil }}}).Loose()
		if err != nil {
			t.Fatal(err)
		}
		k.all(h)
		return h
	}
	loose("one")
	was := folder
	folder = filepath.Join(filepath.Dir(folder), "notes")
	k.rename(was, folder)
	k.same("the renamed folder", k.was(loose("two"), "loose/idea.md"), "two", "one")
	folder = was
	k.same("a new one in its place", k.was(loose("three"), "loose/idea.md"), "three")
}

// saidYes is a project called shop whose versions may go online, and which then is deleted.
func (k kept) saidYes(text string) {
	k.Helper()
	shop := k.project("shop", text, true)
	shop.write("specs/x/spec.md", "of the old one")
	shop.write("memory/MEMORY.md", "old")
	of := k.open()
	k.all(k.history(of))
	if err := k.copyOf(of, "shop").Choose(notes.Online); err != nil {
		k.Fatal(err)
	}
	if err := os.RemoveAll(shop.dir); err != nil {
		k.Fatal(err)
	}
}

// choices is what may leave this computer of the project called shop, as a qbs that starts now sees it.
func (k kept) choices() (all []notes.Choice) {
	k.Helper()
	copies, err := k.open().Copies()
	if err != nil {
		k.Fatal(err)
	}
	for _, c := range copies {
		if c.Project() != "shop" {
			continue
		}
		choice, err := c.Choice()
		if err != nil {
			k.Fatal(err)
		}
		all = append(all, choice)
	}
	return all
}

func (k kept) asks(what string, choices []notes.Choice) {
	k.Helper()
	if slices.Contains(choices, notes.Online) {
		k.Errorf("%s: saved online on the old yes", what)
	}
}

func TestANewProjectAtADeletedOnesPathGetsNeitherItsYesNorItsVersions(t *testing.T) {
	k := keeps(t)
	k.saidYes("one")
	shop := kept{t, k.dir, k.versions}
	shop.write("memory/MEMORY.md", "new")
	k.asks("with only memories", k.choices())
	h := k.named("shop")
	k.same("the old memories are not its own", k.was(h, "memory/MEMORY.md"))
	// What somebody deletes on the page can come back.
	if _, err := h.Keep("memory/MEMORY.md"); err != nil {
		t.Fatal(err)
	}
	k.same("the memory on its page", k.was(h, "memory/MEMORY.md"), "new")
	// The old notes can still be found and brought back, since it may be the old one.
	k.same("the old notes", k.deleted(h), "artifacts/index.md=the same list", "research/a.md=one", "specs/x/spec.md=of the old one")

	shop.write("research/a.md", "of the new one")
	k.asks("with a note", k.choices())
	h = k.named("shop")
	k.same("its own versions", k.was(h, "research/a.md"), "of the new one")
	k.same("nothing of the old", k.deleted(h))
}

func TestANoteThatIsWrittenInAnEmptyFolderIsNotTakenIntoTheOldVersions(t *testing.T) {
	k := keeps(t)
	k.saidYes("one")
	if err := os.MkdirAll(filepath.Join(k.dir, ".research"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := k.history(k.open())
	k.all(h)
	k.write("research/a.md", "of the new one")
	if _, err := h.Keep("research/a.md"); err != nil {
		t.Error(err)
	}
	k.asks("with a note", k.choices())
	k.same("its own versions", k.was(k.named("shop"), "research/a.md"), "of the new one")
}

func TestANoteThatIsBroughtBackBringsTheOldVersionsAlongAndQbsAsksAgain(t *testing.T) {
	k := keeps(t)
	k.saidYes("one")
	shop := kept{t, k.dir, k.versions}
	shop.write("memory/MEMORY.md", "new")
	k.named("shop")
	shop.write("research/a.md", "one")
	h := k.named("shop")
	k.same("its versions", k.was(h, "research/a.md"), "one", "gone", "one")
	k.same("the rest", k.deleted(h), "artifacts/index.md=the same list", "specs/x/spec.md=of the old one")
	k.asks("after bringing back", k.choices())
}

func TestTheYesOnACardOfADeletedProjectDoesNotCountForTheNextOne(t *testing.T) {
	k := keeps(t)
	home := filepath.Join(k.versions+"-of", "shop")
	card := filepath.Join(home, shared.NotesCard)
	if err := errors.Join(os.MkdirAll(home, 0o755), os.WriteFile(card, []byte("---\nsave-online: true\n---\n"), 0o644),
		os.Chtimes(card, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	k.saidYes("one")
	k.project("shop", "of the new one", true)
	k.named("shop")
	k.asks("a new project", k.choices())
}

func TestANewProjectAtARenamedOnesPathDoesNotTakeTheYesOfItsCard(t *testing.T) {
	k := keeps(t)
	home := filepath.Join(k.versions+"-of", "shop")
	if err := errors.Join(os.MkdirAll(home, 0o755), os.WriteFile(filepath.Join(home, shared.NotesCard), []byte("---\nsave-online: false\n---\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	shop := k.project("shop", "one", true)
	of := k.open()
	k.all(k.history(of))
	if err := k.copyOf(of, "shop").Choose(notes.Online); err != nil {
		t.Fatal(err)
	}
	k.rename(shop.dir, filepath.Join(filepath.Dir(k.dir), "store"))
	k.named("store")
	k.project("shop", "of the new one", true)
	k.named("shop")
	k.asks("a new project", k.choices())
}

// worktree makes the project called shop a linked worktree, and returns Git's folder of it.
func (k kept) worktree() string {
	k.Helper()
	git := filepath.Join(k.TempDir(), "worktrees", "shop")
	if err := errors.Join(os.MkdirAll(git, 0o755), os.MkdirAll(k.dir, 0o755),
		os.WriteFile(filepath.Join(git, "gitdir"), []byte(filepath.Join(k.dir, ".git")+"\n"), 0o644),
		os.WriteFile(filepath.Join(k.dir, ".git"), []byte("gitdir: "+git+"\n"), 0o644)); err != nil {
		k.Fatal(err)
	}
	return git
}

func TestANewLinkedWorktreeAtARemovedOnesPathGetsNeitherItsYesNorItsVersions(t *testing.T) {
	k := keeps(t)
	git := k.worktree()
	k.write("research/a.md", "one")
	of := k.open()
	k.all(k.history(of))
	if err := k.copyOf(of, "shop").Choose(notes.Online); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.RemoveAll(k.dir), os.RemoveAll(git)); err != nil {
		t.Fatal(err)
	}
	k.worktree()
	k.write("research/a.md", "of the new one")
	k.asks("a new worktree", k.choices())
	k.same("its own versions", k.was(k.named("shop"), "research/a.md"), "of the new one")
}
