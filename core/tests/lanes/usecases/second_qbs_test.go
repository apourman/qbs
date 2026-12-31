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
	kept := &shelf{workers: []lanes.Worker{{ID: "1", Item: "001-crane", State: lanes.Working, Sandbox: name, Session: "s", From: lanes.Start{Commit: "abc"}}}}
	sandboxes := oneRoom()
	sandboxes.kept[harbor.ChatSandbox()] = true
	kept.chat.Say("Sail", 0) // which the first is answering
	if usecases.NewLookForOthersUseCase(first).Execute(folder) {
		t.Fatal("the first sees another")
	}

	if err := usecases.NewTidyLanesUseCase(kept, second, &bells{}, gitless{}, sandboxes, &booth{}).Execute(t.Context(), folder); err != nil {
		t.Fatal(err)
	}
	if w := kept.workers[0]; w.State != lanes.Working || w.Sandbox != name || !sandboxes.kept[name] {
		t.Errorf("the second ended it: %+v, and its sandbox runs: %v", w, sandboxes.kept[name])
	}
	if !sandboxes.kept[harbor.ChatSandbox()] {
		t.Error("the second closed the chat in the middle of its answer")
	}
	// What has its item not marked as done is that the worker shows as at work.
	show := usecases.NewShowItemUseCase(kept, second)
	if shown, err := show.Execute(usecases.ShowItemInput{Project: harbor, Item: "001-crane"}); err != nil || shown.Worker.State != lanes.Working {
		t.Errorf("the second shows %+v, %v", shown.Worker, err)
	}
	given, err := usecases.NewStartWorkerUseCase(kept, second, lanes.Agents{agent{}}, nil).Execute(usecases.StartWorkerInput{Project: harbor, Item: "001-crane"})
	if err != nil || given.Refusal == "" {
		t.Errorf("the second gives the item away again: %+v, %v", given, err)
	}
	told, err := usecases.NewTellWorkerUseCase(kept, second, nil).Execute(usecases.TellWorkerInput{Project: harbor, ID: "1", CarryOn: true})
	if err != nil || told.Refusal == "" {
		t.Errorf("the second runs it beside the first: %+v, %v", told, err)
	}
	clear := usecases.NewClearLaneUseCase(kept, second, &bells{}, sandboxes, nil, nil)
	if err := clear.Execute(t.Context(), harbor); err == nil || !sandboxes.kept[name] {
		t.Errorf("the second cleared it away: %v, and its sandbox runs: %v", err, sandboxes.kept[name])
	}
	kept.workers[0].Agent = "OpenCode" // a free one
	off := usecases.NewAllowFreeModelsUseCase(&known{shelf: kept, free: true}, second, three)
	if err := off.Execute(usecases.AllowFreeModelsInput{Project: harbor}); err == nil {
		t.Error("the second says nothing of the free worker that goes on in the first")
	}
	// And the first sees the second, whose workers it does not know either.
	if !usecases.NewLookForOthersUseCase(first).Execute(folder) || !usecases.NewLookForOthersUseCase(second).Execute(folder) {
		t.Error("they do not see each other")
	}

	// An update hands over like this: what ran closes, and the successor takes over.
	first.Close()
	if usecases.NewLookForOthersUseCase(second).Execute(folder) {
		t.Error("the first is still seen")
	}
	if shown, err := show.Execute(usecases.ShowItemInput{Project: harbor, Item: "001-crane"}); err != nil || shown.Worker.State != lanes.Failed {
		t.Errorf("once the first is gone, the second shows %+v, %v", shown.Worker, err)
	}
}
