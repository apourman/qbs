package presentation_test

import (
	"io"
	"slices"
	"strings"
	"testing"

	skills "github.com/apourman/qbs/qbs/skills/domain"
	"github.com/apourman/qbs/qbs/skills/presentation"
	app "github.com/apourman/qbs/qbs/skills/usecases"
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
