package usecases_test

import (
	"errors"
	"testing"

	"github.com/apourman/qbs/core/backlog/usecases"
)

func TestListItemsKeepsWhatCouldBeReadBesideTheProblem(t *testing.T) {
	s := two()
	s.err = errors.New("003-c.md is too large")
	items, err := usecases.NewListItemsUseCase(s).Execute()
	if err != s.err || len(items) != 2 || items[1]["waits-on"] != "001" {
		t.Errorf("Execute() = %v, %v, want both items, the second waiting, and the problem", items, err)
	}
}
