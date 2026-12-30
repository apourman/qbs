package usecases_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/core/notes/data"
	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

var written = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

// computer is a home directory with a project in repos/x and a notes folder.
type computer struct {
	t                    *testing.T
	home, project, notes string
	disk                 data.Disk
	moves                notes.Moves
}

func newComputer(t *testing.T) *computer {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &computer{t: t, home: home, project: filepath.Join(home, "repos", "x"), notes: filepath.Join(home, "qbs-notes", "x")}
	c.disk = data.Disk{Home: home, NotesFolders: func() ([]string, error) {
		return []string{filepath.Join(home, "qbs-notes"), filepath.Join(home, "vault")}, nil
	}}
	c.moves = data.Moves{Disk: c.disk, Dir: filepath.Join(home, "moves")}
	if err := os.MkdirAll(filepath.Join(c.project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c *computer) write(dir string, files map[string]string) {
	c.t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			c.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			c.t.Fatal(err)
		}
		if err := os.Chtimes(path, written, written); err != nil {
			c.t.Fatal(err)
		}
	}
}

// read returns every file below dir with its text, without its card.
func (c *computer) read(dir string) map[string]string {
	c.t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if entry != nil && entry.Name() == ".git" {
			return fs.SkipDir
		}
		if err != nil || entry.IsDir() || entry.Name() == "project.md" {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		text, err := os.ReadFile(path)
		files[filepath.ToSlash(name)] = string(text)
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		c.t.Fatal(err)
	}
	return files
}

func (c *computer) is(what, dir string, want map[string]string) {
	c.t.Helper()
	if got := c.read(dir); !maps.Equal(got, want) {
		c.t.Errorf("%s: %s holds %q, want %q", what, dir, got, want)
	}
}

// inUse returns where qbs takes the notes from.
func (c *computer) inUse() string {
	c.t.Helper()
	found, err := app.NewFindNotesUseCase(c.disk).Execute(c.project)
	if err != nil {
		c.t.Fatal(err)
	}
	return found.Dir
}

func (c *computer) show() app.ShownMove {
	c.t.Helper()
	shown, err := app.NewShowMoveUseCase(c.disk, c.moves, func() time.Time { return written.Add(time.Hour) }).Execute(c.project)
	if err != nil {
		c.t.Fatal(err)
	}
	return shown
}

func (c *computer) move() app.MovedNotes {
	c.t.Helper()
	moved, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project)
	if err != nil || moved.Refusal != "" {
		c.t.Fatalf("moving: %q, %v", moved.Refusal, err)
	}
	return moved
}

func (c *computer) back() app.MovedBack {
	c.t.Helper()
	back, err := app.NewMoveNotesBackUseCase(c.disk, c.moves).Execute(c.project)
	if err != nil || back.Refusal != "" || len(back.Left) > 0 {
		c.t.Fatalf("going back: %+v, %v", back, err)
	}
	return back
}

func (c *computer) letGo(missing ...string) app.LetGo {
	c.t.Helper()
	gone, err := app.NewLetOldNotesGoUseCase(c.disk, c.moves).Execute(app.LetOldNotesGoInput{Project: c.project, Missing: missing})
	if err != nil || gone.Refusal != "" {
		c.t.Fatalf("letting go: %+v, %v", gone, err)
	}
	return gone
}

var (
	beside = map[string]string{
		".backlog/items/001-a.md":  "See [the spec](../../.specs/a/spec.md).\n",
		".specs/a/spec.md":         "# A\n",
		".artifacts/a/picture.png": "\x89PNG\x00",
	}
	apart = map[string]string{
		"backlog/items/001-a.md":  "See [the spec](../../specs/a/spec.md).\n",
		"specs/a/spec.md":         "# A\n",
		"artifacts/a/picture.png": "\x89PNG\x00",
	}
)

func with(files map[string]string, more ...string) map[string]string {
	files = maps.Clone(files)
	for i := 0; i < len(more); i += 2 {
		files[more[i]] = more[i+1]
	}
	return files
}

func TestMovingNotesAndLettingTheOldFolderGo(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	if err := os.MkdirAll(filepath.Join(c.project, ".research"), 0o755); err != nil {
		t.Fatal(err)
	}
	if shown := c.show(); shown.State != notes.WithCode || shown.Home != c.notes || shown.Files != 3 || shown.Bytes != 49 || shown.Working || shown.CutOff || len(shown.Beside) != 4 || len(shown.Links) != 0 {
		t.Errorf("before: %+v", shown)
	}
	if _, err := os.Stat(filepath.Join(c.home, "qbs-notes")); err == nil {
		t.Error("looking made the notes folder")
	}

	if moved := c.move(); moved.Compared != 3 || moved.Relinked != 1 || moved.Home != c.notes {
		t.Errorf("moved %+v", moved)
	}
	c.is("moved", c.notes, apart)
	c.is("the old folder", c.project, beside)
	for path := range apart {
		if info, err := os.Stat(filepath.Join(c.notes, filepath.FromSlash(path))); err != nil || !info.ModTime().Equal(written) {
			t.Errorf("%s has another date: %v, %v", path, info, err)
		}
	}
	if info, err := os.Stat(filepath.Join(c.notes, "research")); err != nil || !info.IsDir() {
		t.Errorf("the empty folder did not come: %v", err)
	}
	if c.inUse() != c.notes {
		t.Errorf("qbs looks in %s", c.inUse())
	}
	card, _ := os.ReadFile(filepath.Join(c.notes, "project.md"))
	for _, line := range []string{"\nname: \"x\"\n", "\ncode: \"~/repos/x\"\n", "\nnotes: here\n", "\nsave-online: false\n"} {
		if !strings.Contains(string(card), line) {
			t.Errorf("the card lacks %q: %s", line, card)
		}
	}

	c.write(c.project, map[string]string{".specs/a/spec.md": "# A, by an older qbs\n", ".research/late.md": "[A](../.specs/a/spec.md)"})
	if shown := c.show(); shown.State != notes.OldKept || !slices.Equal(shown.Changed, []string{"research/late.md", "specs/a/spec.md"}) {
		t.Errorf("after: %+v", shown)
	}
	if gone := c.letGo(); gone.Deleted != 4 || gone.Brought != 2 {
		t.Errorf("let go %+v", gone)
	}
	c.is("let go", c.project, map[string]string{})
	if left, _ := filepath.Glob(filepath.Join(c.project, ".[^g]*")); len(left) > 0 {
		t.Errorf("still beside the code: %v", left)
	}
	c.is("in the end", c.notes, with(apart, "specs/a/spec (from the old folder).md", "# A, by an older qbs\n", "research/late.md", "[A](../specs/a/spec.md)"))
	if shown := c.show(); shown.State != notes.InNotes {
		t.Errorf("in the end: %+v", shown)
	}
	if again, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project); err != nil || again.Refusal == "" {
		t.Errorf("moved again: %+v, %v", again, err)
	}
}

func TestGoingBackTakesAlongWhatWasWrittenSince(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	c.write(c.notes, map[string]string{"research/mine.md": "Here before."})
	c.move()
	c.write(c.notes, map[string]string{
		"backlog/items/001-a.md": "Done, see [the spec](../../specs/a/spec.md).\n",
		"backlog/items/002-b.md": "New.\n",
		"specs/a/spec.md":        "# A, in the notes folder\n",
	})
	c.write(c.project, map[string]string{".specs/a/spec.md": "# A, by an older qbs\n"})
	if back := c.back(); back.Brought != 3 {
		t.Errorf("back %+v", back)
	}
	c.is("back", c.project, with(beside,
		".backlog/items/001-a.md", "Done, see [the spec](../../.specs/a/spec.md).\n",
		".backlog/items/002-b.md", "New.\n",
		".specs/a/spec.md", "# A, by an older qbs\n",
		".specs/a/spec (from the notes folder).md", "# A, in the notes folder\n"))
	c.is("the notes folder", c.notes, map[string]string{"research/mine.md": "Here before."})
	if c.inUse() != c.project {
		t.Errorf("qbs looks in %s", c.inUse())
	}
	if shown := c.show(); shown.State != notes.WithCode || shown.CutOff {
		t.Errorf("after going back: %+v", shown)
	}
	if moved := c.move(); moved.Compared != 5 {
		t.Errorf("moved again %+v", moved)
	}
}

func TestLettingGoKeepsBothVersionsAndWhatWasDeletedStaysSo(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, with(beside, ".artifacts/b.txt", "B"))
	c.move()
	c.write(c.notes, map[string]string{"specs/a/spec.md": "# A, in the notes folder\n"})
	c.write(c.project, map[string]string{".specs/a/spec.md": "# A, by an older qbs\n", ".research/late.md": "Late."})
	if err := os.Remove(filepath.Join(c.notes, "artifacts", "a", "picture.png")); err != nil {
		t.Fatal(err)
	}
	if missing := c.show().Missing; !slices.Equal(missing, []string{"artifacts/a/picture.png"}) {
		t.Errorf("it names %v as missing", missing)
	}
	if gone, err := app.NewLetOldNotesGoUseCase(c.disk, c.moves).Execute(app.LetOldNotesGoInput{Project: c.project}); err != nil || gone.Refusal == "" {
		t.Errorf("deleted what only the old folder has: %+v, %v", gone, err)
	}
	c.letGo("artifacts/a/picture.png")
	want := with(apart, "research/late.md", "Late.", "artifacts/b.txt", "B", "specs/a/spec.md", "# A, in the notes folder\n", "specs/a/spec (from the old folder).md", "# A, by an older qbs\n")
	delete(want, "artifacts/a/picture.png")
	c.is("let go", c.notes, want)
}

func TestTheOldFolderStaysWhileItHasTheOnlyCopy(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	c.move()
	if err := os.RemoveAll(filepath.Join(c.notes, "specs")); err != nil {
		t.Fatal(err)
	}
	gone, err := app.NewLetOldNotesGoUseCase(c.disk, c.moves).Execute(app.LetOldNotesGoInput{Project: c.project})
	if err != nil || !strings.Contains(gone.Refusal, "gone for good: specs/a/spec.md") {
		t.Errorf("let go: %+v, %v", gone, err)
	}
	c.is("the old folder", c.project, beside)
	c.back()
	c.is("back", c.project, beside)
}

func TestLinksToTheNotesFolder(t *testing.T) {
	c := newComputer(t)
	home, third := filepath.Join(c.home, "vault", "x"), filepath.Join(c.home, "elsewhere")
	c.write(home, map[string]string{"specs/a/spec.md": "[A](../../.research/a.md)", "project.md": "---\nname: \"The X\"\ncode: ~/repos/x\nsave-online: true\n---\n\nMine.\n"})
	c.write(third, map[string]string{"a.md": "# Elsewhere"})
	c.write(c.project, map[string]string{".backlog/items/001-a.md": "One."})
	for name, to := range map[string]string{".specs": filepath.Join(home, "specs"), ".research": third} {
		if err := os.Symlink(to, filepath.Join(c.project, name)); err != nil {
			t.Skip("no symbolic links here: ", err)
		}
	}
	if shown := c.show(); shown.Home != home || shown.Files != 2 || shown.Here != 1 || shown.Links[filepath.Join(c.project, ".research")] != third || len(shown.Links) != 2 || len(shown.Beside) != 3 {
		t.Errorf("before: %+v", shown)
	}
	if moved := c.move(); moved.Compared != 2 || moved.Here != 1 || moved.Relinked != 1 || moved.Home != home {
		t.Errorf("moved %+v", moved)
	}
	want := map[string]string{"specs/a/spec.md": "[A](../../research/a.md)", "research/a.md": "# Elsewhere", "backlog/items/001-a.md": "One."}
	c.is("moved", home, want)
	card, _ := os.ReadFile(filepath.Join(home, "project.md"))
	if string(card) != "---\nname: \"The X\"\ncode: \"~/repos/x\"\nsave-online: true\nnotes: here\n---\n\nMine.\n" {
		t.Errorf("the card: %s", card)
	}

	c.back()
	c.is("back", home, map[string]string{"specs/a/spec.md": "[A](../../research/a.md)"})
	c.move()
	if gone := c.letGo(); gone.Deleted != 1 {
		t.Errorf("let go %+v", gone)
	}
	c.is("let go", home, want)
	c.is("where a link led", third, map[string]string{"a.md": "# Elsewhere"})
	if left, _ := filepath.Glob(filepath.Join(c.project, ".[^g]*")); len(left) > 0 {
		t.Errorf("still beside the code: %v", left)
	}
}

func TestLinksAmongTheNotes(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	if err := os.Symlink(filepath.FromSlash("a/picture.png"), filepath.Join(c.project, ".artifacts", "latest.png")); err != nil {
		t.Skip("no symbolic links here: ", err)
	}
	c.move()
	c.letGo()
	if text, err := os.ReadFile(filepath.Join(c.notes, "artifacts", "latest.png")); err != nil || string(text) != "\x89PNG\x00" {
		t.Errorf("the link leads to %q, %v", text, err)
	}

	outs := []string{"../.specs/a/spec.md", "../main.go", "a/../../main.go", "/nowhere"}
	if runtime.GOOS == "windows" {
		outs = append(outs, `C:nowhere`, `C:\nowhere`)
	}
	for _, to := range outs {
		c := newComputer(t)
		c.write(c.project, beside)
		at := filepath.Join(c.project, ".artifacts", "out")
		if err := os.Symlink(filepath.FromSlash(to), at); err != nil {
			t.Fatal(err)
		}
		if shown := c.show(); !strings.Contains(shown.Refusal, at) || shown.State != notes.WithCode {
			t.Errorf("a link to %s: %+v", to, shown)
		}
		if moved, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project); err != nil || !strings.Contains(moved.Refusal, at) {
			t.Errorf("moving with a link to %s: %+v, %v", to, moved, err)
		}
		c.is("refused", c.notes, map[string]string{})
	}
}

func TestGoingBackLeavesTheNotesThatNobodyTouched(t *testing.T) {
	c := newComputer(t)
	odd := map[string]string{".backlog/items/001-a.md": "[a](.specs/a.md) [b](../../specs/api.ts) [c](./../../.specs/a.md)", ".specs/a.md": "# A"}
	c.write(c.project, odd)
	c.move()
	c.back()
	c.is("back", c.project, odd)
}

func TestWhatStopsAMove(t *testing.T) {
	for name, test := range map[string]struct {
		files map[string]string // from the home directory
		links map[string]string
		says  string
	}{
		"no notes":              {map[string]string{"repos/x/main.go": ""}, nil, "no notes beside its code"},
		"another version there": {map[string]string{"repos/x/.specs/a.md": "One", "qbs-notes/x/specs/a.md": "Two"}, nil, "other versions of these notes already: specs/a.md"},
		"another project's":     {map[string]string{"repos/x/.specs/a.md": "One", "qbs-notes/x/project.md": "---\ncode: ~/gone/x\n---\n"}, nil, "of a project whose code is in"},
		"a link the other way":  {map[string]string{"repos/x/.specs/a.md": "One", "qbs-notes/x/project.md": ""}, map[string]string{"qbs-notes/x/specs": "repos/x/.specs"}, "inside the project's own folder"},
		"a link to nowhere":     {map[string]string{"repos/x/.specs/a.md": "One"}, map[string]string{"repos/x/.research": "away"}, "leads to no folder of notes now"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newComputer(t)
			c.write(c.home, test.files)
			for at, to := range test.links {
				if err := os.Symlink(filepath.Join(c.home, to), filepath.Join(c.home, at)); err != nil {
					t.Skip("no symbolic links here: ", err)
				}
			}
			before := c.read(filepath.Join(c.home, "repos"))
			moved, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project)
			if err != nil || !strings.Contains(moved.Refusal, test.says) {
				t.Errorf("says %q, %v", moved.Refusal, err)
			}
			c.is("refused", filepath.Join(c.home, "repos"), before)
		})
	}
}

// cutOff stops everything at one of the calls that change something, as if the power went, or
// after it.
type cutOff struct {
	notes.Moves
	at    *int
	after bool
	// meanwhile is run at each copy.
	meanwhile func(path string)
}

var errCut = errors.New("cut off")

func (c cutOff) do(change func() error) error {
	*c.at--
	if *c.at > 0 {
		return change()
	}
	if *c.at == 0 && c.after {
		_ = change()
	}
	return errCut
}

func (c cutOff) Begin(project string, move notes.Move) error {
	return c.do(func() error { return c.Moves.Begin(project, move) })
}
func (c cutOff) Keep(project string, copied ...notes.Copied) error {
	return c.do(func() error { return c.Moves.Keep(project, copied...) })
}
func (c cutOff) Forget(project string) error {
	return c.do(func() error { return c.Moves.Forget(project) })
}
func (c cutOff) Copy(way notes.Way, step notes.Step) error {
	if c.meanwhile != nil {
		c.meanwhile(step.Path)
	}
	return c.do(func() error { return c.Moves.Copy(way, step) })
}
func (c cutOff) Remove(folders notes.Folders, files map[string]notes.File) (left []string, err error) {
	err = c.do(func() error { left, err = c.Moves.Remove(folders, files); return err })
	return left, err
}
func (c cutOff) PutHere(home, project string, here bool) error {
	return c.do(func() error { return c.Moves.PutHere(home, project, here) })
}

func TestACutOffAnywhereLosesNothingAndCanBeStartedAgain(t *testing.T) {
	newer := "# A, by an older qbs\n"
	for name, run := range map[string]func(c *computer) error{
		"move": func(c *computer) error {
			_, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project)
			return err
		},
		"back": func(c *computer) error {
			_, err := app.NewMoveNotesBackUseCase(c.disk, c.moves).Execute(c.project)
			return err
		},
		"let go": func(c *computer) error {
			_, err := app.NewLetOldNotesGoUseCase(c.disk, c.moves).Execute(app.LetOldNotesGoInput{Project: c.project})
			return err
		},
	} {
		for _, after := range []bool{false, true} {
			for at := 1; ; at++ {
				c := newComputer(t)
				c.write(c.project, beside)
				if name != "move" {
					c.move()
					c.write(c.project, map[string]string{".specs/a/spec.md": newer})
					c.write(c.notes, map[string]string{"specs/new.md": "New."})
				}
				whole, left := c.moves, at
				c.moves = cutOff{whole, &left, after, nil}
				err := run(c)
				c.moves = whole
				if err == nil && left > 0 {
					if at < 3 {
						t.Errorf("%s changes only %d things", name, at-1)
					}
					break
				}
				switch name {
				case "move":
					c.is("cut off", c.project, beside)
					if c.inUse() == c.project {
						// A note that changed since, and one that is gone.
						c.write(c.project, map[string]string{".specs/a/spec.md": newer})
						if err := os.Remove(filepath.Join(c.project, ".artifacts", "a", "picture.png")); err != nil {
							t.Fatal(err)
						}
						c.move()
						// What came before the cut-off stays, though its old one is gone.
						got := c.read(c.notes)
						delete(got, "artifacts/a/picture.png")
						want := with(apart, "specs/a/spec.md", newer)
						delete(want, "artifacts/a/picture.png")
						if !maps.Equal(got, want) {
							t.Errorf("moved after a cut-off: %q, want %q", got, want)
						}
					}
				case "back":
					if c.show().State == notes.OldKept {
						c.back()
					}
					c.is("back after a cut-off", c.project, with(beside, ".specs/a/spec.md", newer, ".specs/a/spec (from the notes folder).md", "# A\n", ".specs/new.md", "New."))
					c.move()
					c.is("moved after that", c.notes, with(apart, "specs/a/spec.md", newer, "specs/a/spec (from the notes folder).md", "# A\n", "specs/new.md", "New."))
				case "let go":
					if c.show().State == notes.OldKept {
						c.letGo()
					}
					c.is("let go after a cut-off", c.notes, with(apart, "specs/a/spec (from the old folder).md", newer, "specs/new.md", "New."))
					c.is("the old folder", c.project, map[string]string{})
				}
				if t.Failed() {
					t.Fatalf("%s, cut off at change %d, after it: %v", name, at, after)
				}
			}
		}
	}
}

// The disk may not have what a program wrote just before the power went.
func TestAPowerCutThatLeavesAnEmptyCopyStopsNothing(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	whole, left := c.moves, 9
	c.moves = cutOff{whole, &left, false, nil}
	if _, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project); !errors.Is(err, errCut) {
		t.Fatal(err)
	}
	c.moves = whole
	copies := c.read(c.notes)
	if len(copies) == 0 {
		t.Fatal("nothing was copied yet")
	}
	for name := range copies {
		if err := os.Truncate(filepath.Join(c.notes, filepath.FromSlash(name)), 0); err != nil {
			t.Fatal(err)
		}
	}
	if !c.show().CutOff {
		t.Error("it does not say that a move was cut off")
	}
	c.move()
	c.is("moved", c.notes, apart)
}

func TestANoteThatChangesWhileItIsCopiedIsNotLost(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	whole, never, writes := c.moves, 1<<30, 0
	c.moves = cutOff{whole, &never, false, func(path string) {
		if writes++; writes <= 3 {
			c.write(c.project, map[string]string{".specs/a/spec.md": strings.Repeat("More. ", writes), ".research/new.md": "New."})
		}
	}}
	c.move()
	c.is("moved", c.notes, with(apart, "specs/a/spec.md", "More. More. More. ", "research/new.md", "New."))

	never = 1 << 30
	c = newComputer(t)
	c.write(c.project, beside)
	c.moves = cutOff{c.moves, &never, false, func(string) {
		writes++
		c.write(c.project, map[string]string{".specs/a/spec.md": strings.Repeat("More. ", writes)})
	}}
	if moved, err := app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project); err != nil || !strings.Contains(moved.Refusal, "specs/a/spec.md") {
		t.Errorf("a note that never stops changing: %+v, %v", moved, err)
	}
	if c.inUse() != c.project {
		t.Errorf("qbs looks in %s", c.inUse())
	}
}

// The review of this move found most of these.
func TestNoLinkMakesQbsDeleteOrWriteWhereItShouldNot(t *testing.T) {
	back := func(c *computer) string {
		back, err := app.NewMoveNotesBackUseCase(c.disk, c.moves).Execute(c.project)
		return back.Refusal + fmt.Sprint(err)
	}
	letGo := func(c *computer) string {
		gone, err := app.NewLetOldNotesGoUseCase(c.disk, c.moves).Execute(app.LetOldNotesGoInput{Project: c.project})
		return gone.Refusal + fmt.Sprint(err)
	}
	for name, link := range map[string][2]string{
		"the old folder to the new": {"repos/x/.specs", "qbs-notes/x/specs"},
		"the new folder to the old": {"qbs-notes/x/specs", "repos/x/.specs"},
		"the new folder elsewhere":  {"qbs-notes/x/artifacts", "rules"},
		"the old folder elsewhere":  {"repos/x/.specs", "rules"},
		"a new one elsewhere":       {"repos/x/.research", "rules"},
	} {
		for does, run := range map[string]func(*computer) string{"going back": back, "letting go": letGo} {
			t.Run(name+", "+does, func(t *testing.T) {
				c := newComputer(t)
				c.write(c.project, beside)
				c.write(c.home, map[string]string{"rules/mine.md": "Mine."})
				c.move()
				at := filepath.Join(c.home, link[0])
				if err := os.RemoveAll(at); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(c.home, link[1]), at); err != nil {
					t.Skip("no symbolic links here: ", err)
				}
				if said := run(c); !strings.Contains(said, "Nothing was changed") {
					t.Errorf("it says %s", said)
				}
				c.is("elsewhere", filepath.Join(c.home, "rules"), map[string]string{"mine.md": "Mine."})
				if text, err := os.ReadFile(filepath.Join(c.home, "qbs-notes", "x", "specs", "a", "spec.md")); err != nil || string(text) != "# A\n" {
					t.Errorf("the note is %q, %v", text, err)
				}
			})
		}
	}
}

func TestALinkInThePlaceOfANoteTakesNoNote(t *testing.T) {
	for name, link := range map[string][2]string{
		"an old note to nowhere":     {"repos/x/.specs/a/spec.md", "nowhere"},
		"an old note to the new one": {"repos/x/.specs/a/spec.md", "qbs-notes/x/specs/a/spec.md"},
		"a new note to the old one":  {"qbs-notes/x/specs/a/spec.md", "repos/x/.specs/a/spec.md"},
	} {
		for _, back := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, back %v", name, back), func(t *testing.T) {
				c := newComputer(t)
				c.write(c.project, beside)
				c.move()
				at := filepath.Join(c.home, link[0])
				if err := os.Remove(at); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(c.home, link[1]), at); err != nil {
					t.Skip("no symbolic links here: ", err)
				}
				before := []map[string]string{texts(t, c.project), texts(t, c.notes)}
				var said string
				if back {
					back, err := app.NewMoveNotesBackUseCase(c.disk, c.moves).Execute(c.project)
					said = back.Refusal + fmt.Sprint(err)
				} else {
					gone, err := app.NewLetOldNotesGoUseCase(c.disk, c.moves).Execute(app.LetOldNotesGoInput{Project: c.project, AllMissing: true})
					said = gone.Refusal + fmt.Sprint(err)
				}
				if !strings.Contains(said, at) || !maps.Equal(before[0], texts(t, c.project)) || !maps.Equal(before[1], texts(t, c.notes)) {
					t.Errorf("it says %q, and there are %q and %q", said, texts(t, c.project), texts(t, c.notes))
				}
				if shown := c.show(); shown.State != notes.OldKept || !strings.Contains(shown.Refusal, at) {
					t.Errorf("it shows %+v", shown)
				}
			})
		}
	}
}

// texts returns what the files below dir hold, but not what links lead to.
func texts(t *testing.T, dir string) map[string]string {
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		text, err := os.ReadFile(path)
		files[path] = string(text)
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return files
}

// Whatever people, agents and cut-offs do in whatever order, the last thing written in a note is
// still somewhere, unless someone deleted it.
func TestNoNoteIsEverLost(t *testing.T) {
	first, err := strconv.Atoi(os.Getenv("QBS_TEST_MOVES")) // to look at others
	if err != nil {
		first = 1000
	}
	for seed := first; seed < first+150; seed++ {
		dice := rand.New(rand.NewPCG(uint64(seed), 223))
		c := newComputer(t)
		whole := c.moves
		names := []string{"specs/a.md", "specs/x", "specs/x (from the old folder)", "research/b.md", "backlog/items/c.md"}
		live, done, texted, count := map[string]bool{}, []string{}, map[string][]string{}, 0
		// write writes in a note, puts an older text back as Git does, deletes it, or puts a
		// link in its place.
		write := func(home bool) {
			name := names[dice.IntN(len(names))]
			at, other := filepath.Join(c.project, "."+name), filepath.Join(c.notes, name)
			if home {
				at, other = other, at
			}
			inUse := home == (c.inUse() == c.notes)
			was, _ := os.ReadFile(at)
			what := dice.IntN(10)
			// Whoever changes the note that qbs shows is done with what it was. The other
			// one may be the work of somebody who does not know of the move.
			twin, _ := os.ReadFile(other)
			if inUse && (what != 9 || string(twin) != string(was)) {
				delete(live, string(was))
			}
			if !inUse {
				still := false
				for _, text := range texts(t, c.notes) {
					still = still || text == string(was)
				}
				if c.inUse() != c.notes || !still {
					delete(live, string(was))
				}
			}
			switch {
			case what < 2:
				_ = os.Remove(at)
				done = append(done, "delete "+at)
			case what == 2 && len(texted[at]) > 0:
				_ = os.Remove(at)
				c.write(filepath.Dir(at), map[string]string{filepath.Base(at): texted[at][0]})
				done = append(done, "put back "+texted[at][0]+" to "+at)
			case what > 7:
				if info, err := os.Lstat(other); what == 9 && (err != nil || !info.Mode().IsRegular()) {
					return // it would lead to nothing
				}
				_ = os.Remove(at)
				_ = os.MkdirAll(filepath.Dir(at), 0o755)
				to := other
				if what == 8 { // to nothing, or to another note in the folder
					to = []string{"nowhere", "a.md", "x"}[dice.IntN(3)]
				}
				if os.Symlink(to, at) == nil {
					done = append(done, "link "+at+" to "+to)
				}
			default:
				count++
				text := fmt.Sprintf("Text %d.", count)
				_ = os.Remove(at)
				c.write(filepath.Dir(at), map[string]string{filepath.Base(at): text})
				live[text] = true
				texted[at] = append(texted[at], text)
				done = append(done, "write "+text+" to "+at)
			}
		}
		write(false)
		for range 14 {
			left := 1 << 30
			if dice.IntN(2) == 0 {
				left = 1 + dice.IntN(12)
			}
			c.moves = cutOff{whole, &left, dice.IntN(2) == 0, nil}
			var said any
			var err error
			switch at := dice.IntN(8); at {
			case 0, 1:
				said, err = app.NewMoveNotesUseCase(c.disk, c.moves).Execute(c.project)
			case 2:
				said, err = app.NewMoveNotesBackUseCase(c.disk, c.moves).Execute(c.project)
			case 3:
				said, err = app.NewLetOldNotesGoUseCase(c.disk, c.moves).Execute(app.LetOldNotesGoInput{Project: c.project, AllMissing: dice.IntN(2) == 0})
			default:
				write(at%2 == 0)
				continue
			}
			done = append(done, fmt.Sprintf("%T %+v, %v", said, said, err))
			if err != nil && !errors.Is(err, errCut) {
				t.Fatalf("seed %d: %s", seed, strings.Join(done, "\n"))
			}
			there := map[string]bool{}
			for _, dir := range []string{c.project, c.notes} {
				for _, text := range texts(t, dir) {
					there[text] = true
				}
			}
			for text := range live {
				if !there[text] {
					t.Fatalf("seed %d lost %q:\n%s", seed, text, strings.Join(done, "\n"))
				}
			}
		}
	}
}

func TestACodexSessionShows(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	now := time.Now()
	log := filepath.Join(c.home, ".codex", "sessions", filepath.FromSlash(now.Format("2006/01/02")), "a.jsonl")
	line, _ := json.Marshal(map[string]any{"type": "session_meta", "payload": map[string]string{"cwd": filepath.Join(c.project, ".git")}})
	c.write(filepath.Dir(log), map[string]string{"a.jsonl": string(line) + "\n{}\n"})
	if err := os.Chtimes(log, now, now); err != nil {
		t.Fatal(err)
	}
	if shown, err := app.NewShowMoveUseCase(c.disk, c.moves, time.Now).Execute(c.project); err != nil || !shown.Working {
		t.Errorf("%+v, %v", shown, err)
	}
}

func TestASessionThatWorksShows(t *testing.T) {
	c := newComputer(t)
	c.write(c.project, beside)
	now := func() time.Time { return written.Add(9 * time.Minute) }
	show := app.NewShowMoveUseCase(c.disk, c.moves, now)
	if shown, err := show.Execute(c.project); err != nil || !shown.Working || !shown.Last.Equal(written) {
		t.Errorf("a note written 9 minutes ago: %+v, %v", shown, err)
	}
	c = newComputer(t)
	c.write(c.project, beside)
	log := filepath.Dir(c.disk.ClaudeMemory(c.project)) + "--claude-worktrees-one/a.jsonl"
	c.write(filepath.Dir(log), map[string]string{"a.jsonl": "{}"})
	later := written.Add(time.Hour)
	if err := os.Chtimes(log, later, later); err != nil {
		t.Fatal(err)
	}
	if shown, err := app.NewShowMoveUseCase(c.disk, c.moves, func() time.Time { return later }).Execute(c.project); err != nil || !shown.Working || !shown.Last.Equal(later) {
		t.Errorf("a session in a worktree: %+v, %v", shown, err)
	}
}
