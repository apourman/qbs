package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestOnlyTextOfAVersionIsRead(t *testing.T) {
	read := app.NewReadVersionUseCase(&past{texts: map[string]string{"text": "one", "picture": "\xff\x00"}})
	for id, want := range map[string]struct {
		text    string
		refusal notes.Refusal
	}{"": {}, "text": {text: "one"}, "picture": {refusal: notes.PastNotText}, "unknown": {refusal: notes.NoSuchPast}} {
		if text, refusal, err := read.Execute(id); err != nil || text != want.text || refusal != want.refusal {
			t.Errorf("%q: %q %q %v", id, text, refusal, err)
		}
	}
}
