package usecases_test

import (
	"slices"
	"testing"
	"time"

	domain "github.com/apourman/qbs/core/usage/domain"
	"github.com/apourman/qbs/core/usage/usecases"
)

type logs []domain.Entry

func (l logs) Entries(time.Time) ([]domain.Entry, error) { return l, nil }

func (logs) Project(folder string) string { return map[string]string{"tree": "shop"}[folder] + "!" }

func TestReportUsageCountsAReplyOnceAndPutsTheMostFirst(t *testing.T) {
	used := func(id, model, folder string, tokens int64) domain.Entry {
		return domain.Entry{ID: id, Agent: domain.Claude, Model: model, Folder: folder, Tokens: domain.Tokens{Input: tokens}}
	}
	rows, err := usecases.NewReportUsageUseCase(logs{
		used("a", "small", "tree", 1), used("a", "small", "tree", 1), // one reply told twice
		used("", "big", "tree", 2), used("", "big", "tree", 3), // each a use of its own
		used("b", "<synthetic>", "tree", 9),
		used("c", "small", "tree", 0),
	}).Execute(usecases.ReportUsageInput{Days: 7})
	if err != nil {
		t.Fatal(err)
	}
	want := []usecases.Row{
		{Project: "shop!", Agent: domain.Claude, Model: "big", Tokens: domain.Tokens{Input: 5}},
		{Project: "shop!", Agent: domain.Claude, Model: "small", Tokens: domain.Tokens{Input: 1}},
	}
	if !slices.Equal(rows, want) {
		t.Errorf("got %v, want %v", rows, want)
	}
}
