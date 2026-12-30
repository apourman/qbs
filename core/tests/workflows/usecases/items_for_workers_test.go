package usecases_test

import (
	"context"
	"strings"
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	items "github.com/apourman/qbs/core/backlog/usecases"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// crane is a backlog of one item.
type crane struct{ item backlog.Item }

type (
	listsCrane   struct{ *crane }
	updatesCrane struct{ *crane }
)

func (c listsCrane) Execute() ([]backlog.Item, error) { return []backlog.Item{c.item}, nil }
func (c updatesCrane) Execute(in items.UpdateItemInput) (items.UpdateItemResult, error) {
	return items.UpdateItemResult{Refusal: c.item.Change(in.Changes)}, nil
}

func backlogOf(status string) *crane {
	return &crane{backlog.Item{"id": "001-crane", "title": `"Crane: lift"`, "status": status, "body": "It lifts."}}
}

type starts struct {
	refusal string
	asked   *workers.StartWorkerInput
}

func (s starts) Execute(in workers.StartWorkerInput) (workers.StartWorkerResult, error) {
	*s.asked = in
	if s.refusal != "" {
		return workers.StartWorkerResult{Refusal: s.refusal}, nil
	}
	return workers.StartWorkerResult{Worker: lanes.Worker{ID: "7"}}, nil
}

func TestGivingAnItemToAWorker(t *testing.T) {
	for name, c := range map[string]struct {
		item, status, refusal string
		worker, then          string
	}{
		"an open one":            {"001-crane", "open", "", "7", "doing"},
		"one that is done":       {"001-crane", "done", "", "", "done"},
		"one that is not there":  {"002-rope", "open", "", "", "open"},
		"one the lane refuses":   {"001-crane", "open", "No worker can take this.", "", "open"},
		"one that waits already": {"001-crane", "doing", "", "7", "doing"},
	} {
		list, asked := backlogOf(c.status), workers.StartWorkerInput{}
		built := 0
		now := func(run func() error) {
			if err := run(); err != nil {
				t.Error(err)
			}
		}
		given, err := workflows.NewGiveItemToWorkerUseCase(listsCrane{list}, starts{c.refusal, &asked}, updatesCrane{list}, builds{&built}, now).Execute(workflows.GiveItemToWorkerInput{Item: c.item})
		if err != nil || given.Worker != c.worker || (given.Refusal == "") != (c.worker != "") || list.item["status"] != c.then {
			t.Errorf("%s: %+v, %v, and it is %s", name, given, err, list.item["status"])
		}
		if (built == 1) != (c.worker != "") {
			t.Errorf("%s: it was built %d times", name, built)
		}
		if c.worker != "" && (asked.Title != "Crane: lift" || !strings.Contains(asked.Task, "It lifts.")) {
			t.Errorf("%s: the worker was asked %+v", name, asked)
		}
	}
}

type builds struct{ times *int }

func (b builds) Execute(workers.RunWorkerInput) error { *b.times++; return nil }

type ends struct{ ended *lanes.WorkerEnded }

func (e ends) Execute(workers.RunWorkerInput) (*lanes.WorkerEnded, error) { return e.ended, nil }

func TestAnItemIsOpenAgainWhenNothingCameOfIt(t *testing.T) {
	nothing := &lanes.WorkerEnded{Item: "001-crane"}
	for _, c := range []struct {
		ended        *lanes.WorkerEnded
		status, then string
	}{{nothing, "doing", "open"}, {nil, "doing", "doing"}, {nothing, "dropped", "dropped"}} {
		list := backlogOf(c.status)
		if err := workflows.NewBuildItemUseCase(ends{c.ended}, listsCrane{list}, updatesCrane{list}).Execute(workers.RunWorkerInput{}); err != nil || list.item["status"] != c.then {
			t.Errorf("%+v: it is %s, %v", c, list.item["status"], err)
		}
	}
}

type brings struct{ done *lanes.WorkDone }

func (b brings) Execute(context.Context, workers.BringInWorkInput) (workers.BroughtInWork, error) {
	return workers.BroughtInWork{Merged: lanes.Merged{Brought: lanes.Brought{Branch: "next"}}, Done: b.done}, nil
}

type confirms struct{ done *lanes.WorkDone }

func (c confirms) Execute(workers.ConfirmCheckInput) (*lanes.WorkDone, error) { return c.done, nil }

func TestAnItemIsDoneOnlyWhenNothingIsLeft(t *testing.T) {
	for _, c := range []struct {
		done *lanes.WorkDone
		then string
	}{{nil, "doing"}, {&lanes.WorkDone{Item: "001-crane"}, "done"}} {
		list := backlogOf("doing")
		if merged, err := workflows.NewBringInItemUseCase(brings{c.done}, updatesCrane{list}).Execute(t.Context(), workers.BringInWorkInput{}); err != nil || merged.Brought.Branch != "next" || list.item["status"] != c.then {
			t.Errorf("brought in with %v: it is %s, %+v, %v", c.done, list.item["status"], merged, err)
		}
		list = backlogOf("doing")
		if err := workflows.NewCheckItemUseCase(confirms{c.done}, updatesCrane{list}).Execute(workers.ConfirmCheckInput{}); err != nil || list.item["status"] != c.then {
			t.Errorf("checked with %v: it is %s, %v", c.done, list.item["status"], err)
		}
	}
}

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
