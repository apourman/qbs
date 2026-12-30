package usecases_test

import (
	"errors"
	"path/filepath"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// disk has the folders in folders, by paths with slashes.
type disk struct {
	folders    []string
	homes      []notes.Home
	last       []notes.Home
	unreadable error
}

func (d disk) has(path string) bool {
	for _, folder := range d.folders {
		if folder == filepath.ToSlash(path) {
			return true
		}
	}
	return false
}
func (d disk) HasNotes(path, _ string) bool       { return d.has(path) }
func (d disk) IsRepository(project string) bool   { return d.has(filepath.Join(project, ".git")) }
func (d disk) Parent(path string) string          { return filepath.Dir(path) }
func (d disk) Homes(string) ([]notes.Home, error) { return d.homes, d.unreadable }
func (d disk) Last(string) []notes.Home           { return d.last }
func (d disk) Same(path, project string) bool {
	return d.has(path) && filepath.ToSlash(path) == filepath.ToSlash(project)
}
func (d disk) Another(path, project string) bool {
	return d.has(path) && filepath.ToSlash(path) != filepath.ToSlash(project)
}
func (d disk) ClaudeMemory(project string) string {
	return filepath.Join("/claude", filepath.Base(project))
}

func TestFindNotes(t *testing.T) {
	home := []notes.Home{{Dir: filepath.FromSlash("/notes/x"), Code: filepath.FromSlash("/code/x")}}
	settled := []notes.Home{{Dir: filepath.FromSlash("/notes/x"), Code: filepath.FromSlash("/code/x"), NotesHere: true}}
	for name, test := range map[string]struct {
		disk disk
		// dir, backlog, specs and memory are where they are.
		dir, backlog, specs, memory string
		apart, thereSpecs           bool
	}{
		"beside the code": {
			disk{folders: []string{"/code/x/.git", "/code/x/.backlog", "/claude/x"}, homes: home},
			"/code/x", "/code/x/.backlog", "/code/x/.specs", "/claude/x", false, false,
		},
		"in the notes folder": {
			disk{folders: []string{"/code/x/.git", "/code/x", "/notes/x/backlog", "/notes/x/specs", "/claude/x"}, homes: home},
			"/notes/x", "/notes/x/backlog", "/notes/x/specs", "/claude/x", true, true,
		},
		"in the notes folder, with Claude's memories": {
			disk{folders: []string{"/notes/x/backlog", "/notes/x/memory", "/claude/x"}, homes: home},
			"/notes/x", "/notes/x/backlog", "/notes/x/specs", "/notes/x/memory", true, false,
		},
		"in the notes folder by its card, with a stray folder beside the code": {
			disk{folders: []string{"/code/x", "/code/x/.git", "/code/x/.specs", "/notes/x/backlog"}, homes: settled},
			"/notes/x", "/notes/x/backlog", "/notes/x/specs", "/claude/x", true, false,
		},
		"beside the code, with another project's card of the same name": {
			disk{folders: []string{"/code/x", "/code/x/.git", "/code/x/.specs", "/other/x", "/notes/x/specs"}, homes: []notes.Home{{Dir: "/notes/x", Code: filepath.FromSlash("/other/x"), NotesHere: true}}},
			"/code/x", "/code/x/.backlog", "/code/x/.specs", "/claude/x", false, true,
		},
		"beside the code, with the card of one of the same name that is gone": {
			disk{folders: []string{"/code/x", "/code/x/.git", "/code/x/.specs", "/notes/x/specs"}, homes: []notes.Home{{Dir: "/notes/x", Code: filepath.FromSlash("/gone/x"), NotesHere: true}}},
			"/code/x", "/code/x/.backlog", "/code/x/.specs", "/claude/x", false, true,
		},
		"code of a repository in a folder called specs": {
			disk{folders: []string{"/code/x/.git", "/code/x/specs"}},
			"", "/code/x/.backlog", "/code/x/.specs", "/claude/x", false, false,
		},
		"a folder of notes and no code": {
			disk{folders: []string{"/code/x/specs"}},
			"/code/x", "/code/x/.backlog", "/code/x/specs", "/claude/x", false, true,
		},
		"another project's of the same name": {
			disk{folders: []string{"/other/x", "/notes/x/backlog"}, homes: []notes.Home{{Dir: "/notes/x", Code: filepath.FromSlash("/other/x")}}},
			"", "/code/x/.backlog", "/code/x/.specs", "/claude/x", false, false,
		},
		"an earlier notes folder, after the code moved": {
			disk{folders: []string{"/other/x", "/old/x/specs"}, homes: []notes.Home{{Dir: "/notes/x", Code: filepath.FromSlash("/other/x")}, {Dir: filepath.FromSlash("/old/x"), Code: filepath.FromSlash("/gone/x")}}},
			"/old/x", "/old/x/backlog", "/old/x/specs", "/claude/x", true, true,
		},
		"in the notes folder, whose folder was deleted whole": {
			disk{folders: []string{"/code/x", "/claude/x"}, last: []notes.Home{{Dir: filepath.FromSlash("/notes/x")}}},
			"/notes/x", "/notes/x/backlog", "/notes/x/specs", "/claude/x", true, false,
		},
		"in the notes folder, under the name that the code had": {
			disk{folders: []string{"/code/x", "/notes/old/specs"}, last: []notes.Home{{Dir: filepath.FromSlash("/notes/old"), Code: "/code/old", NotesHere: true}}},
			"/notes/old", "/notes/old/backlog", "/notes/old/specs", "/claude/x", true, true,
		},
		"where the notes were last, with the card of another project by now": {
			disk{folders: []string{"/code/x", "/other/x", "/notes/x/specs"}, last: []notes.Home{{Dir: "/notes/x", Code: "/other/x"}}},
			"", "/code/x/.backlog", "/code/x/.specs", "/claude/x", false, false,
		},
		"beside the code, though they were in the notes folder last": {
			disk{folders: []string{"/code/x", "/code/x/.specs"}, last: []notes.Home{{Dir: "/notes/x"}}},
			"/code/x", "/code/x/.backlog", "/code/x/.specs", "/claude/x", false, true,
		},
	} {
		found, err := app.NewFindNotesUseCase(test.disk).Execute(filepath.FromSlash("/code/x"))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := filepath.ToSlash(found.Dir); got != test.dir || found.Apart != test.apart {
			t.Errorf("%s: in %q, apart %v; want %q, %v", name, got, found.Apart, test.dir, test.apart)
		}
		for kind, want := range map[string]string{"backlog": test.backlog, "specs": test.specs, shared.Memory: test.memory} {
			if got := filepath.ToSlash(found.Folders[kind].Path); got != want {
				t.Errorf("%s: %s in %q, want %q", name, kind, got, want)
			}
		}
		if found.Folders["specs"].There != test.thereSpecs {
			t.Errorf("%s: specs are there: %v", name, !test.thereSpecs)
		}
	}
}

func TestFindNotesSaysWhenTheNotesFoldersCannotBeRead(t *testing.T) {
	broken := errors.New("no settings")
	if _, err := app.NewFindNotesUseCase(disk{unreadable: broken}).Execute("/code/x"); !errors.Is(err, broken) {
		t.Errorf("nothing beside the code: %v", err)
	}
	if _, err := app.NewFindNotesUseCase(disk{folders: []string{"/code/x/.specs"}, unreadable: broken}).Execute(filepath.FromSlash("/code/x")); err != nil {
		t.Errorf("notes beside the code: %v", err)
	}
}
