package presentation_test

import (
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/notes/presentation"
	"github.com/apourman/qbs/core/shared/domain"
)

type findProject struct{}

func (findProject) Execute(string) (string, error) { return "/code/x", nil }

type findNotes struct{ dir string }

func (f findNotes) Execute(string) (domain.Notes, error) {
	return domain.Notes{Dir: f.dir, Folders: map[string]domain.NoteFolder{"specs": {Path: "/notes/a\x1b[2J\nb/specs"}}}, nil
}

func TestNotesPrintsOneLineOrFails(t *testing.T) {
	cwd := func() (string, error) { return "/code/x/sub", nil }
	for _, test := range []struct {
		dir       string
		args      []string
		out, says string
	}{
		{"/notes/x", nil, "/notes/x\n", ""},
		{"/notes/x", []string{"specs"}, "/notes/a?[2J?b/specs\n", ""},
		{"", nil, "", "no notes for /code/x; run qbs init first"},
		{"", []string{"specs"}, "", "no notes for /code/x; run qbs init first"},
		{"/notes/x", []string{"spec"}, "", `notes knows no "spec", only backlog, specs, research, artifacts and memory`},
		{"/notes/x", []string{"specs", "research"}, "", "notes takes one kind of note at most: backlog, specs, research, artifacts or memory"},
	} {
		var out strings.Builder
		says := ""
		if err := (presentation.Commands{FindProject: findProject{}, FindNotes: findNotes{test.dir}}).Notes(test.args, cwd, &out); err != nil {
			says = err.Error()
		}
		if out.String() != test.out || says != test.says {
			t.Errorf("notes %q in %q: %q and %q, want %q and %q", test.args, test.dir, out.String(), says, test.out, test.says)
		}
	}
}
