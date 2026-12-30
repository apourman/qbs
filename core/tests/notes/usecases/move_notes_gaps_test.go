package usecases_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

// refusedToMove expects that looking and moving both say all of says, and that nothing was
// copied.
func (c *computer) refusedToMove(says ...string) {
	c.t.Helper()
	notesFolder := filepath.Dir(c.notes)
	before := texts(c.t, notesFolder)
	shown := c.show()
	moved, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project)
	if err != nil {
		c.t.Fatal(err)
	}
	for _, say := range says {
		if !strings.Contains(shown.Refusal, say) || !strings.Contains(moved.Refusal, say) {
			c.t.Errorf("it shows %q and says %q, not %q", shown.Refusal, moved.Refusal, say)
		}
	}
	if after := texts(c.t, notesFolder); !maps.Equal(before, after) {
		c.t.Errorf("the notes folder held %q and holds %q", before, after)
	}
}

// link makes a link at at that leads to to, or skips the test.
func (c *computer) link(to, at string) {
	c.t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		c.t.Skip("no symbolic links here: ", err)
	}
}

func TestAMoveHidesNoLooseNote(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	c.write(c.notes, map[string]string{"idea.md": "Loose.", "Ideas/deep/two.html": "Loose too.", "picture.png": "p"})
	c.refusedToMove(c.notes, "Ideas/deep/two.html, idea.md")
	if found, err := c.disk.Loose(); err != nil || !slices.Equal(found.Paths, []string{"x/Ideas/deep/two.html", "x/idea.md"}) {
		t.Errorf("the loose notes: %q, %v", found.Paths, err)
	}
	if err := os.RemoveAll(c.notes); err != nil {
		t.Fatal(err)
	}
	// In a folder that is a project's already, none of them is listed as loose.
	c.write(c.notes, map[string]string{"project.md": "", "idea.md": "The project's."})
	c.move()
}

func TestAProjectCalledLooseNotesDoesNotMove(t *testing.T) {
	c := newComputer(t)
	c.project = filepath.Join(c.home, "repos", "Loose notes")
	c.write(c.project, beside)
	c.refusedToMove("Loose notes", "notes of no project")
}

func TestLinksInTheNotesFolderAreSeenBeforeAnythingIsCopied(t *testing.T) {
	// A linked folder of notes that is in the notes folder already has a link that leads out.
	c := newComputer(t)
	c.write(c.project, map[string]string{".research/r.md": "R."})
	c.write(c.notes, map[string]string{"specs/a.md": "A."})
	c.link(filepath.Join(c.notes, "specs"), filepath.Join(c.project, ".specs"))
	c.link(filepath.FromSlash("../../away"), filepath.Join(c.notes, "specs", "out"))
	c.refusedToMove(filepath.Join(c.notes, "specs", "out"), "Nothing was changed")

	// A link to a folder, or a file, is where a folder belongs.
	for name, put := range map[string]func(c *computer, at string){
		"a link": func(c *computer, at string) { c.link("b", at) },
		"a file": func(c *computer, at string) { c.write(filepath.Dir(at), map[string]string{"a": "A file."}) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newComputer(t)
			c.write(c.project, beside)
			c.write(c.notes, map[string]string{"specs/b/mine.md": "Mine."})
			put(c, filepath.Join(c.notes, "specs", "a"))
			c.refusedToMove(filepath.Join(c.notes, "specs", "a"), "Nothing was changed")
		})
	}

	// A file where a folder of notes itself belongs.
	c = newComputer(t)
	c.write(c.project, beside)
	c.write(c.notes, map[string]string{"specs": "A file."})
	c.refusedToMove(filepath.Join(c.notes, "specs"), "Nothing was changed")

	// And a folder where a note belongs.
	c = newComputer(t)
	c.write(c.project, beside)
	c.write(c.notes, map[string]string{"specs/a/spec.md/mine.md": "Mine."})
	c.refusedToMove(filepath.Join(c.notes, "specs", "a", "spec.md"), "Nothing was changed")
}

func TestALinkInTheOldFolderStopsGoingBackBeforeAnythingIsCopied(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	c.move()
	at := filepath.Join(c.project, ".specs", "a")
	if err := os.Rename(at, filepath.Join(c.project, ".specs", "b")); err != nil {
		t.Fatal(err)
	}
	c.link("b", at)
	// The backlog comes before the specs, so it would have been copied first.
	c.write(c.notes, map[string]string{"backlog/items/002-b.md": "New.", "specs/a/new.md": "New."})
	before := texts(t, c.project)
	back, err := app.NewMoveNotesBackUseCase(c.disk, c.moves).Execute(c.project)
	if err != nil || !strings.Contains(back.Refusal, at) || !strings.Contains(back.Refusal, "Nothing was changed") {
		t.Errorf("going back: %+v, %v", back, err)
	}
	if after := texts(t, c.project); !maps.Equal(before, after) {
		t.Errorf("the old folder held %q and holds %q", before, after)
	}
}

func TestAFileInThePlaceOfTheOldFolderStopsGoingBack(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	c.move()
	at := filepath.Join(c.project, ".specs")
	if err := os.RemoveAll(at); err != nil {
		t.Fatal(err)
	}
	c.write(c.project, map[string]string{".specs": "A file."})
	back, err := app.NewMoveNotesBackUseCase(c.disk, c.moves).Execute(c.project)
	if err != nil || !strings.Contains(back.Refusal, at) || !strings.Contains(back.Refusal, "Nothing was changed") {
		t.Errorf("going back: %+v, %v", back, err)
	}
}

// renameTo renames the project's folder.
func (c *computer) renameTo(name string) {
	c.t.Helper()
	to := filepath.Join(filepath.Dir(c.project), name)
	if err := os.Rename(c.project, to); err != nil {
		c.t.Fatal(err)
	}
	c.project = to
}

func TestARenamedProjectIsNotOfferedItsOldNotesAgain(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	c.move()
	c.renameTo("y")
	c.write(c.notes, map[string]string{"specs/a/spec.md": "# Newer\n"})
	folder := filepath.Join(filepath.Dir(c.notes), "y")
	c.refusedToMove(c.notes, folder, filepath.Join(c.home, "repos", "x"), "Nothing was changed")

	// What the card then says is this project, under the folder's old name.
	card := filepath.Join(c.notes, "project.md")
	text, err := os.ReadFile(card)
	if err != nil {
		t.Fatal(err)
	}
	c.write(c.notes, map[string]string{"project.md": strings.Replace(string(text), "~/repos/x", "~/repos/y", 1)})
	c.refusedToMove(c.notes, folder)

	// Once renamed as it says, the newer text is the one in use.
	if err := os.Rename(c.notes, folder); err != nil {
		t.Fatal(err)
	}
	if c.inUse() != folder {
		t.Errorf("qbs looks in %s", c.inUse())
	}
}

func TestOtherProjectsInTheNotesFolderStopNoMove(t *testing.T) {
	for name, test := range map[string]func(c *computer){
		// One whose code is gone, with other notes.
		"gone": func(c *computer) {
			c.write(filepath.Dir(c.notes), map[string]string{"old/project.md": "---\ncode: ~/repos/old\nnotes: here\n---\n", "old/specs/other/spec.md": "O", "old/artifacts/index.md": "O"})
			c.write(c.project, map[string]string{".artifacts/index.md": "Mine."})
		},
		// A copy, beside the one that is still there.
		"copied": func(c *computer) {
			c.write(filepath.Dir(c.notes), map[string]string{"old/project.md": "---\ncode: ~/repos/old\nnotes: here\n---\n", "old/specs/a/spec.md": "O"})
			c.write(c.home, map[string]string{"repos/old/main.go": ""})
		},
		// One that has its notes beside its code.
		"not moved": func(c *computer) {
			c.write(filepath.Dir(c.notes), map[string]string{"old/project.md": "---\ncode: ~/repos/old\n---\n", "old/specs/a/spec.md": "O"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newComputer(t)
			c.write(c.project, beside)
			test(c)
			c.move()
		})
	}
}

// lastSeen is a disk that remembers where the project's notes were.
type lastSeen struct {
	data.Disk
	homes []notes.Home
}

func (d lastSeen) Last(string) []notes.Home { return d.homes }

func TestTheVersionsTellARenamedProjectWhoseNotesHaveOtherNames(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	old := filepath.Join(filepath.Dir(c.notes), "old")
	c.write(old, map[string]string{"project.md": "---\ncode: ~/repos/old\nnotes: here\n---\n", "specs/other/spec.md": "O"})
	disk := lastSeen{c.disk, []notes.Home{{Dir: old, Code: filepath.Join(c.home, "repos", "old"), NotesHere: true}}}
	moved, err := app.NewMoveNotesUseCase(disk, c.moves).Execute(c.project)
	if err != nil || !strings.Contains(moved.Refusal, old) {
		t.Errorf("moving: %+v, %v", moved, err)
	}
}

// folds says whether the disk of dir takes two spellings for one name, as Windows does.
func folds(t *testing.T, dir string) bool {
	if err := os.WriteFile(filepath.Join(dir, "fold"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := os.Stat(filepath.Join(dir, "FOLD"))
	return err == nil
}

// recased renames a file in the notes folder in capitals only, and writes text in it if
// there is any.
func (c *computer) recased(from, to, text string) {
	c.t.Helper()
	if err := os.Rename(filepath.Join(c.notes, filepath.FromSlash(from)), filepath.Join(c.notes, filepath.FromSlash(to))); err != nil {
		c.t.Fatal(err)
	}
	if text != "" {
		c.write(c.notes, map[string]string{to: text})
	}
}

// lowered has the files with their names in small letters, as two disks may spell them.
func lowered(t *testing.T, files map[string]string) map[string]string {
	low := map[string]string{}
	for name, text := range files {
		if _, twice := low[strings.ToLower(name)]; twice {
			t.Errorf("%s is there twice", name)
		}
		low[strings.ToLower(name)] = text
	}
	return low
}

func TestANoteRenamedInCapitalsStopsNothing(t *testing.T) {
	for _, edited := range []string{"", "# Edited\n"} {
		c := newComputer(t)
		insensitive := folds(t, t.TempDir())
		c.write(c.project, map[string]string{".specs/a/spec.md": "# A\n"})
		c.write(c.notes, map[string]string{"research/mine.md": "Here before."})
		c.move()
		c.recased("specs/a/spec.md", "specs/a/Spec.md", edited)
		c.recased("research/mine.md", "research/Mine.md", "")
		if missing := c.show().Missing; insensitive && len(missing) > 0 {
			t.Errorf("it names %v as missing", missing)
		}
		back := c.back()
		want := map[string]string{".specs/a/spec.md": "# A\n"}
		if edited != "" {
			want[".specs/a/spec.md"] = edited
		}
		if !insensitive { // the old name and the new one are two files there
			continue
		}
		if (edited == "") != (back.Brought == 0) {
			t.Errorf("edited %q: %+v", edited, back)
		}
		if got := lowered(t, c.read(c.project)); !maps.Equal(got, want) {
			t.Errorf("edited %q: the old folder holds %q, want %q", edited, got, want)
		}
		c.is("what was there before stays", c.notes, map[string]string{"research/Mine.md": "Here before."})
	}
}

func TestANoteRenamedInCapitalsLetsTheOldFolderGo(t *testing.T) {
	c := newComputer(t)
	insensitive := folds(t, t.TempDir())
	c.write(c.project, map[string]string{".specs/a/spec.md": "# A\n"})
	c.move()
	c.recased("specs/a/spec.md", "specs/a/Spec.md", "")
	c.write(c.project, map[string]string{".specs/a/spec.md": "# A, by an older qbs\n"})
	if !insensitive {
		c.letGo("specs/a/spec.md")
		return
	}
	if gone := c.letGo(); gone.Brought != 1 || len(gone.Missing) > 0 {
		t.Errorf("let go %+v", gone)
	}
	c.is("both versions", c.notes, map[string]string{"specs/a/Spec.md": "# A\n", "specs/a/spec (from the old folder).md": "# A, by an older qbs\n"})
}

func TestANoteThatTheNotesFolderHasInOtherCapitals(t *testing.T) {
	for text, says := range map[string]string{"# A\n": "", "# Other\n": "other versions of these notes already"} {
		c := newComputer(t)
		insensitive := folds(t, t.TempDir())
		c.write(c.project, map[string]string{".specs/a/spec.md": "# A\n"})
		c.write(c.notes, map[string]string{"specs/a/Spec.md": text})
		switch {
		case !insensitive: // two files
			c.move()
		case says == "":
			c.move()
			c.is("kept once", c.notes, map[string]string{"specs/a/Spec.md": text})
		default:
			moved, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project)
			if err != nil || !strings.Contains(moved.Refusal, says) {
				t.Errorf("moving: %+v, %v", moved, err)
			}
			c.is("nothing was copied over", c.notes, map[string]string{"specs/a/Spec.md": text})
		}
	}
}
