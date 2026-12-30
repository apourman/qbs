package usecases_test

import (
	"errors"
	"slices"
	"testing"

	keeping "github.com/apourman/qbs/core/notes/usecases"
	making "github.com/apourman/qbs/core/projects/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// bringing stands in for the use cases that bring a project in, and notes the order.
type bringing struct {
	did     []string
	refusal string
	fails   string
}

func (b *bringing) step(name string) error {
	b.did = append(b.did, name)
	if b.fails == name {
		return errors.New("no")
	}
	return nil
}

type (
	lookAt   struct{ *bringing }
	copyCode struct{ *bringing }
	pick     struct{ *bringing }
	takeNote struct{ *bringing }
	memory   struct{ *bringing }
	restore  struct{ *bringing }
	finish   struct{ *bringing }
)

func (b lookAt) Execute(making.LookAtOriginalInput) (making.LookedAt, error) {
	return making.LookedAt{Name: "box", Refusal: b.refusal}, b.step("look")
}
func (b copyCode) Execute(making.BringCodeInput) (making.BroughtCode, error) {
	return making.BroughtCode{}, b.step("code")
}
func (b pick) Execute(making.BringFilesInput) (making.BroughtFiles, error) {
	return making.BroughtFiles{}, b.step("files")
}
func (b takeNote) Execute(keeping.BringNotesInput) (keeping.BroughtIn, error) {
	return keeping.BroughtIn{}, b.step("notes")
}
func (b memory) Execute(string) (keeping.KeptMemories, error) {
	return keeping.KeptMemories{}, b.step("memories")
}
func (b restore) Execute(string) error { return b.step("restore") }
func (b finish) Execute(string) error  { return b.step("finish") }

func TestBringingInStopsAtWhatFails(t *testing.T) {
	for name, c := range map[string]struct {
		refusal, fails string
		done           []string
		name           string
	}{
		"all of it": {"", "", []string{"look", "code", "restore", "files", "notes", "memories", "finish"}, "box"},
		"refused":   {"taken", "", []string{"look"}, ""},
		"notes":     {"", "notes", []string{"look", "code", "restore", "files", "notes"}, ""},
	} {
		b := &bringing{refusal: c.refusal, fails: c.fails}
		var failed []string
		done := workflows.NewBringInProjectUseCase(lookAt{b}, copyCode{b}, pick{b}, takeNote{b}, memory{b}, restore{b}, finish{b}).Execute(workflows.BringInProjectInput{
			Paths: []string{".env"},
			Report: func(step workflows.Step) {
				if step.State == workflows.Failed {
					failed = append(failed, step.Name)
				}
			},
		})
		if !slices.Equal(b.did, c.done) || done.Name != c.name || done.Refusal != c.refusal || c.fails != "" && !slices.Equal(failed, []string{c.fails}) {
			t.Errorf("%s: did %v, %+v, failed %v", name, b.did, done, failed)
		}
	}
}
