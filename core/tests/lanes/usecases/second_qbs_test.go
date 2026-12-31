package usecases_test

import (
	"testing"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

func TestASecondQbsLeavesTheWorkersOfTheFirstAtWork(t *testing.T) {
	locks, folder := t.TempDir(), "/work"
	first, second := &lanefiles.Shift{Locks: locks}, &lanefiles.Shift{Locks: locks}
	t.Cleanup(first.Close)
	t.Cleanup(second.Close)
	name := harbor.Sandbox(1)
	kept := &shelf{workers: []lanes.Worker{{ID: "1", Item: "001-crane", State: lanes.Working, Sandbox: name}}}
	sandboxes := oneRoom()
	if !usecases.NewLookAfterFolderUseCase(first).Execute(folder) {
		t.Fatal("the first does not look after its folder")
	}

	if err := usecases.NewTidyLanesUseCase(kept, second, &bells{}, gitless{}, sandboxes, &booth{}).Execute(t.Context(), folder); err != nil {
		t.Fatal(err)
	}
	if w := kept.workers[0]; w.State != lanes.Working || w.Sandbox != name || !sandboxes.kept[name] {
		t.Errorf("the second ended it: %+v, and its sandbox runs: %v", w, sandboxes.kept[name])
	}
	// What has its item not marked as done is that the worker shows as at work.
	show := usecases.NewShowItemUseCase(kept, second)
	if shown, err := show.Execute(usecases.ShowItemInput{Project: harbor, Item: "001-crane"}); err != nil || shown.Worker.State != lanes.Working {
		t.Errorf("the second shows %+v, %v", shown.Worker, err)
	}
	if usecases.NewLookAfterFolderUseCase(second).Execute(folder) {
		t.Error("the second looks after the folder of the first")
	}

	// An update hands over like this: what ran closes, and the successor takes the folder.
	first.Close()
	if shown, err := show.Execute(usecases.ShowItemInput{Project: harbor, Item: "001-crane"}); err != nil || shown.Worker.State != lanes.Failed {
		t.Errorf("once the first is gone, the second shows %+v, %v", shown.Worker, err)
	}
	if !usecases.NewLookAfterFolderUseCase(second).Execute(folder) || usecases.NewLookAfterFolderUseCase(first).Execute(folder) {
		t.Error("the second does not take over")
	}
}
