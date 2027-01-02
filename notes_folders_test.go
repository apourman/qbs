package qbs

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const noteTemplates = "core/workspace/data/templates/canonical"

var (
	// notesFolder matches a folder of notes beside the code, by name. A file such as
	// spec.backlog.md is none.
	notesFolder = regexp.MustCompile(`(^|[^\w>])\.(backlog|specs|research|artifacts)\b`)
	// notesStandIn matches what stands for the folder qbs prints, as <specs> does.
	notesStandIn = regexp.MustCompile(`<(backlog|specs|research|artifacts)>`)
)

// guessesNotes lists where the files of one skill or guide, by path, guess where notes
// are instead of asking qbs.
func guessesNotes(files map[string]string) []string {
	var errs []string
	all := strings.Join(slices.Collect(maps.Values(files)), "\n")
	for _, path := range slices.Sorted(maps.Keys(files)) {
		for i, line := range strings.Split(files[path], "\n") {
			if notesFolder.MatchString(line) {
				errs = append(errs, path+": line "+strconv.Itoa(i+1)+" names a folder of notes; use the one `qbs notes <kind>` prints")
			}
		}
		for _, kind := range notesStandIn.FindAllStringSubmatch(files[path], -1) {
			if says := path + ": " + kind[0] + " stands for a folder, but nothing says that `qbs notes " + kind[1] + "` prints it"; !strings.Contains(all, "qbs notes "+kind[1]) && !slices.Contains(errs, says) {
				errs = append(errs, says)
			}
		}
	}
	return errs
}

// TestSkillsAskWhereNotesAre keeps the skills and the shared instructions working for
// projects whose notes are not beside their code.
func TestSkillsAskWhereNotesAre(t *testing.T) {
	read := func(root string) map[string]map[string]string {
		found := map[string]map[string]string{}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			path = filepath.ToSlash(path)
			switch {
			case err != nil:
				return err
			// What an older qbs wrote stays as it was. Tests make both kinds of project.
			case d.IsDir() && d.Name() == "legacy":
				return filepath.SkipDir
			case d.IsDir() || strings.HasPrefix(d.Name(), "test_"):
				return nil
			}
			text, err := os.ReadFile(path)
			// A skill's files are read together, and any other file by itself.
			of := path
			if rest, ok := strings.CutPrefix(path, ".agents/skills/"); ok {
				of, _, _ = strings.Cut(rest, "/")
			}
			if found[of] == nil {
				found[of] = map[string]string{}
			}
			found[of][path] = string(text)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	skills, templates := read(".agents/skills"), read(noteTemplates)
	if len(skills) < 30 || templates[noteTemplates+"/instructions.md"] == nil {
		t.Fatalf("read %d skills and %d templates", len(skills), len(templates))
	}
	for _, group := range []map[string]map[string]string{skills, templates} {
		for _, files := range group {
			for _, e := range guessesNotes(files) {
				t.Error(e)
			}
		}
	}
}

func TestGuessesNotes(t *testing.T) {
	const asks = "`<specs>` stands for the folder that `qbs notes specs` prints.\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  int
	}{
		"asks":             {map[string]string{"SKILL.md": asks + "Read `<specs>/chat/spec.md`."}, 0},
		"asks once":        {map[string]string{"SKILL.md": asks, "MORE.md": "Read `<specs>/chat/spec.md`."}, 0},
		"folder":           {map[string]string{"SKILL.md": "Read `.specs/chat/spec.md`."}, 1},
		"bare folder":      {map[string]string{"SKILL.md": ".backlog"}, 1},
		"under a checkout": {map[string]string{"run.py": `root / ".backlog/items"` + "\ncd ~/app/.research"}, 2},
		"never asks":       {map[string]string{"SKILL.md": "Read `<specs>/a.md` and `<specs>/b.md`."}, 1},
		"asks another":     {map[string]string{"SKILL.md": asks + "`<backlog>/items/`"}, 1},
		"only a file name": {map[string]string{"SKILL.md": "`chat.backlog.md`, `<name>.backlog.md`, the research"}, 0},
	} {
		if got := guessesNotes(c.files); len(got) != c.want {
			t.Errorf("%s: got %q, want %d", name, got, c.want)
		}
	}
}
