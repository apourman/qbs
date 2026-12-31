package usecases_test

import (
	"slices"
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
	"github.com/apourman/qbs/core/overview/usecases"
)

type listing []string

func (l listing) Ports() []string { return slices.Clone(l) }

func TestFindWorkAsksEachAppThatRunsOnce(t *testing.T) {
	found := &instances{running: map[string]overview.Running{"1": {AtWork: "1 worker is at work."}, "2": {}, "4318": {AtWork: "2 chats are at work."}}}
	got := usecases.NewFindWorkUseCase(found, listing{"1", "4318", "2", "3"}, "4318").Execute()
	if want := []string{"1 worker is at work.", "2 chats are at work."}; !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}
