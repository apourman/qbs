package usecases_test

import (
	"errors"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

func TestTurningOnSavingIsRefusedInWords(t *testing.T) {
	d := newDesk()
	for want, in := range map[notes.Refusal]app.TurnOnSavingInput{
		notes.NoSuchPlace:  {Place: "elsewhere", Repository: "x"},
		notes.NoRepository: {Place: notes.OnGitHub, Repository: "../x"},
	} {
		if got := d.turnOn(t, in); got != want {
			t.Errorf("%+v: %q", in, got)
		}
	}
	d.github.fails = map[string]error{"make": errors.New("It is not private.")}
	if got := d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: "x"}); got != "It is not private." || d.targets[notes.OnGitHub].Repository != "" {
		t.Errorf("%q, %+v", got, d.targets)
	}
	d.github.address = ""
	if got := d.turnOn(t, app.TurnOnSavingInput{Place: notes.OnGitHub, Repository: "x"}); got != notes.NotConnected {
		t.Errorf("without GitHub: %q", got)
	}
}
