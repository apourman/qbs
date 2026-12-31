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
	in := lanes.Brought{Branch: "next", Commit: "def"}
	return workers.BroughtInWork{Merged: lanes.Merged{Brought: in}, Worker: lanes.Worker{Item: "001-crane", Brought: in, Report: lanes.Report{Summary: "It lifts now."}}, Done: b.done}, nil
}

type addsCrane struct{ *crane }

func (c addsCrane) Execute(in items.AddToItemInput) (backlog.Refusal, error) {
	c.item["body"] += "\n\n" + in.Text
	return "", nil
}

// reminds counts how often the chat was told that its list may go on.
type reminds struct{ times *int }

func (r reminds) Execute(lanes.Project) error { *r.times++; return nil }

type confirms struct{ done *lanes.WorkDone }

func (c confirms) Execute(workers.ConfirmCheckInput) (*lanes.WorkDone, error) { return c.done, nil }

func TestAnItemIsDoneOnlyWhenNothingIsLeft(t *testing.T) {
	for _, c := range []struct {
		done *lanes.WorkDone
		then string
	}{{nil, "doing"}, {&lanes.WorkDone{Item: "001-crane"}, "done"}} {
		list, reminded := backlogOf("doing"), 0
		if brought, err := workflows.NewBringInItemUseCase(brings{c.done}, addsCrane{list}, updatesCrane{list}, reminds{&reminded}).Execute(t.Context(), workers.BringInWorkInput{}); err != nil || brought.Merged.Brought.Branch != "next" || list.item["status"] != c.then {
			t.Errorf("brought in with %v: it is %s, %+v, %v", c.done, list.item["status"], brought, err)
		}
		if !strings.Contains(list.item["body"], "It lifts now.") || reminded != 1 {
			t.Errorf("it says %s, and the chat was reminded %d times", list.item["body"], reminded)
		}
		list = backlogOf("doing")
		if err := workflows.NewCheckItemUseCase(confirms{c.done}, addsCrane{list}, updatesCrane{list}, reminds{&reminded}).Execute(workers.ConfirmCheckInput{}); err != nil || list.item["status"] != c.then {
			t.Errorf("checked with %v: it is %s, %v", c.done, list.item["status"], err)
		}
	}
}

type givesUp struct{ refusal string }

func (g givesUp) Execute(workers.GiveUpItemInput) (string, error) { return g.refusal, nil }

func TestAnItemThatTheChatLeavesIsOpenAgainAndSaysWhy(t *testing.T) {
	for refusal, then := range map[string]string{"": "open", "A worker is at it.": "doing"} {
		list := backlogOf("doing")
		got, err := workflows.NewLeaveItemUseCase(givesUp{refusal}, addsCrane{list}, updatesCrane{list}).Execute(workers.GiveUpItemInput{Item: "001-crane", Why: "It needs a key."})
		if err != nil || got != refusal || list.item["status"] != then || strings.Contains(list.item["body"], "It needs a key.") != (refusal == "") {
			t.Errorf("%q: %q, %v, and it is %+v", refusal, got, err, list.item)
		}
	}
}

type changesList struct {
	left  string
	ended *lanes.WorkerEnded
}

func (c changesList) Execute(workers.ChangeListInput) (string, *lanes.WorkerEnded, error) {
	return c.left, c.ended, nil
}

func TestAnItemThatIsTakenOutHalfDoneIsOpenAgainAndSaysSo(t *testing.T) {
	for left, then := range map[string]string{"7": "open", "": "doing"} {
		list := backlogOf("doing")
		err := workflows.NewChangeItemsListUseCase(changesList{left: left}, listsCrane{list}, addsCrane{list}, updatesCrane{list}).Execute(workers.ChangeListInput{Change: workers.TakeOut, Item: "001-crane"})
		if err != nil || list.item["status"] != then || strings.Contains(list.item["body"], "What worker 7 made for it is kept") != (left != "") {
			t.Errorf("left by worker %q: %v, and it is %+v", left, err, list.item)
		}
	}
}

// One whose worker waited for an answer and had made nothing is open again too, once it is taken
// out or that worker is stopped.
func TestAnItemWhoseAskingWorkerIsEndedIsOpenAgain(t *testing.T) {
	ended := &lanes.WorkerEnded{Item: "001-crane"}
	list := backlogOf("doing")
	err := workflows.NewChangeItemsListUseCase(changesList{ended: ended}, listsCrane{list}, addsCrane{list}, updatesCrane{list}).Execute(workers.ChangeListInput{Change: workers.TakeOut, Item: "001-crane"})
	if err != nil || list.item["status"] != "open" {
		t.Errorf("taken out: %v, and it is %+v", err, list.item)
	}
	list = backlogOf("doing")
	if err := workflows.NewStopItemWorkerUseCase(stopsWorker{ended}, listsCrane{list}, updatesCrane{list}).Execute(workers.StopWorkerInput{ID: "7"}); err != nil || list.item["status"] != "open" {
		t.Errorf("stopped: %v, and it is %+v", err, list.item)
	}
}

type stopsWorker struct{ ended *lanes.WorkerEnded }

func (s stopsWorker) Execute(workers.StopWorkerInput) (*lanes.WorkerEnded, error) {
	return s.ended, nil
}
