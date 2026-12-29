package presentation_test

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/skills/presentation"
	skills "github.com/apourman/qbs/core/skills/domain"
	app "github.com/apourman/qbs/core/skills/usecases"
)

// askingSync asks about one skill per expected answer.
type askingSync struct {
	prompts int
	answers []bool
}

func (s *askingSync) Execute(confirm skills.ConfirmReplacement) (app.SyncSkillsResult, error) {
	for range s.prompts {
		answer, err := confirm("mine", "target")
		if err != nil {
			return app.SyncSkillsResult{}, err
		}
		s.answers = append(s.answers, answer)
	}
	return app.SyncSkillsResult{}, nil
}

func TestReplacementPromptTakesOneLinePerAnswer(t *testing.T) {
	// Enter, CRLF Enter, no, yes, words, a spaced yes, yes without a newline, end of input.
	input := "\n\r\nn\ny\nyes please\n  YES \r\ny"
	sync := &askingSync{prompts: 8}
	if err := (presentation.Commands{SyncSkills: sync}).Run([]string{"sync"}, strings.NewReader(input), io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []bool{false, false, false, true, false, true, true, false}
	if !slices.Equal(sync.answers, want) {
		t.Fatalf("answers = %v, want %v", sync.answers, want)
	}
}

// odd holds what would clear the screen and start a line of its own, and shown
// is how a line shows it.
const odd, shown = "a\x1b[2J\nb", "a?[2J?b"

type oddSkills struct{}

func (oddSkills) Execute() (app.ListSkillsResult, error) {
	return app.ListSkillsResult{Catalog: "c/" + odd, Targets: []string{"t/" + odd}, Names: []string{odd}}, nil
}

type oddImport struct{}

func (oddImport) Execute(in app.ImportSkillsInput) ([]string, error) {
	_, err := in.Confirm("mine", "t/"+odd)
	return []string{odd, "plain"}, err
}

type done struct{}

func (done) Execute(string) error { return nil }

type oddSync struct{}

func (oddSync) Execute(skills.ConfirmReplacement) (app.SyncSkillsResult, error) {
	return app.SyncSkillsResult{}, nil
}

type noAgents struct{}

func (noAgents) Execute() (int, error) { return 0, nil }

type oddInstructions struct{}

func (oddInstructions) Execute() ([]string, error) { return []string{"i/" + odd, "j"}, nil }

func TestSkillsPrintsEachNameOnItsLine(t *testing.T) {
	commands := presentation.Commands{
		ImportSkills: oddImport{}, ListSkills: oddSkills{}, SyncSkills: oddSync{}, RemoveSkill: done{},
		InstallAgents: noAgents{}, SyncInstructions: oddInstructions{},
	}
	for args, want := range map[string]string{
		"list":     "Catalog: c/" + shown + "\nGlobal targets:\n  t/" + shown + "\nSkills:\n  " + shown + "\n",
		"import x": "Skill \"mine\" already exists in t/" + shown + ". Replace it? [y/N] Imported and synchronized 2 skill(s): " + shown + ", plain\n",
		"remove":   "Removed skill " + shown + " from the catalog and managed targets\n",
	} {
		words := strings.Fields(args)
		if args == "remove" {
			words = append(words, odd)
		}
		var out strings.Builder
		if err := commands.Run(words, strings.NewReader(""), &out); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("skills %s prints %q, want %q", args, out.String(), want)
		}
	}
	var out strings.Builder
	if err := commands.Sync(strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if want := "Synchronized shared instructions: i/" + shown + ", j\n"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("sync prints %q, want it to end %q", out.String(), want)
	}
}
