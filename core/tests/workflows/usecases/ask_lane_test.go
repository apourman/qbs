package usecases_test

import (
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

type shows struct{ worker lanes.Worker }

func (s shows) Execute(in workers.ShowItemInput) (workers.ShownItem, error) {
	if in.Item != s.worker.Item || in.Project.Name != "harbor" {
		return workers.ShownItem{}, nil
	}
	return workers.ShownItem{Worker: s.worker}, nil
}

func TestWhatKeepsAnItemFromBeingDone(t *testing.T) {
	left := lanes.Report{Left: []string{"on Windows"}}
	for name, c := range map[string]struct {
		worker lanes.Worker
		want   backlog.Refusal
	}{
		"no worker had it":           {lanes.Worker{}, ""},
		"another item waits":         {lanes.Worker{Item: "002-rope", State: lanes.Finished, Made: "abc", Report: left}, ""},
		"a worker is at it":          {lanes.Worker{Item: "001-crane", State: lanes.Working}, backlog.AtWork},
		"it waits":                   {lanes.Worker{Item: "001-crane", State: lanes.Finished, Made: "abc", Report: left}, backlog.Unchecked},
		"it waits, in the project":   {lanes.Worker{Item: "001-crane", State: lanes.Finished, Made: "abc", Report: left, Brought: lanes.Brought{Commit: "def"}}, backlog.Unchecked},
		"it waits, from one stopped": {lanes.Worker{Item: "001-crane", State: lanes.Stopped, Made: "abc", Report: left}, backlog.Unchecked},
		"the user checked it":        {lanes.Worker{Item: "001-crane", State: lanes.Finished, Made: "abc", Report: left, Checked: true}, ""},
		"nothing was left":           {lanes.Worker{Item: "001-crane", State: lanes.Finished, Made: "abc"}, ""},
	} {
		if why, err := workflows.NewAskLaneUseCase(shows{c.worker}, lanes.Project{Name: "harbor"}).Execute("001-crane"); err != nil || why != c.want {
			t.Errorf("%s: %q, %v", name, why, err)
		}
	}
}
