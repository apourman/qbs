package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// shelf keeps the workers of one lane.
type shelf struct {
	lanes.Lanes
	lane    lanes.Lane
	workers []lanes.Worker
	chat    lanes.Chat
	gone    bool
	served  lanes.Served
}

func (s *shelf) Lane(lanes.Project) (lanes.Lane, error)          { return s.lane, nil }
func (s *shelf) SaveLane(_ lanes.Project, lane lanes.Lane) error { s.lane = lane; return nil }
func (s *shelf) FreeModels(lanes.Project) (bool, error)          { return false, nil }
func (s *shelf) Workers(lanes.Project) ([]lanes.Worker, error)   { return slices.Clone(s.workers), nil }
func (s *shelf) Chat(lanes.Project) (lanes.Chat, error)          { return s.chat, nil }
func (s *shelf) UpdateChat(_ lanes.Project, change func(*lanes.Chat)) (lanes.Chat, error) {
	change(&s.chat)
	return s.chat, nil
}
func (s *shelf) Projects() ([]lanes.Project, error) { return []lanes.Project{harbor}, nil }
func (s *shelf) Gone(lanes.Project) bool            { return s.gone }
func (s *shelf) Forget(lanes.Project) error         { return nil }
func (s *shelf) Worker(_ lanes.Project, id string) (lanes.Worker, error) {
	return s.Update(lanes.Project{}, id, func(*lanes.Worker) bool { return false })
}

func (s *shelf) Add(_ lanes.Project, worker lanes.Worker) (lanes.Worker, error) {
	worker.ID = "9"
	s.workers = append(s.workers, worker)
	return worker, nil
}

func (s *shelf) Update(_ lanes.Project, id string, change func(*lanes.Worker) bool) (lanes.Worker, error) {
	i := slices.IndexFunc(s.workers, func(w lanes.Worker) bool { return w.ID == id })
	worker := s.workers[i]
	if change(&worker) {
		s.workers[i] = worker
	}
	return s.workers[i], nil
}

// crew runs the workers whose ids it has.
type crew struct {
	lanes.Shift
	on, rung []string
}

// No other qbs is at the folder of a crew.
func (c *crew) Serve(string)                        {}
func (c *crew) Elsewhere(string) bool               { return false }
func (c *crew) AwaitClosed(context.Context, string) {}

func (c *crew) On(_ lanes.Project, id string) bool {
	return id == "" && len(c.on) > 0 || slices.Contains(c.on, id)
}
func (c *crew) Begin(_ lanes.Project, id string) { c.on = append(c.on, id) }
func (c *crew) End(lanes.Project, string)        { c.on = nil }

func (c *crew) Hold(lanes.Project, string) func() { return func() {} }
func (c *crew) Ring(_ lanes.Project, id string)   { c.rung = append(c.rung, id) }

// bells counts how often each chat was woken.
type bells struct {
	lanes.Calls
	woken int
	open  bool
	busy  bool
}

func (b *bells) Wake(lanes.Project)          { b.woken++ }
func (b *bells) End(lanes.Project)           { b.open = false }
func (b *bells) Now(lanes.Project) lanes.Now { return lanes.Now{Open: b.open, Busy: b.busy} }

// rooms are sandboxes by name, and whether each runs.
type rooms struct {
	lanes.Rooms
	kept map[string]bool
}

func (r rooms) Kept(context.Context) (map[string]bool, error) { return r.kept, nil }
func (r rooms) Remove(_ context.Context, name string) error   { delete(r.kept, name); return nil }
func (r rooms) Close(_ context.Context, name string) error    { r.kept[name] = false; return nil }
func (r rooms) Forget(lanes.Project) error                    { return nil }
func oneRoom() rooms                                          { return rooms{kept: map[string]bool{harbor.Sandbox(1): true}} }
func ready(id string, left ...string) lanes.Worker {
	return lanes.Worker{ID: id, Item: "001-crane", State: lanes.Finished, Made: "abc", Report: lanes.Report{Left: left}}
}

type merges struct{ lanes.Code }

func (merges) BringIn(context.Context, lanes.Project, lanes.Worker) (lanes.Merged, error) {
	return lanes.Merged{Brought: lanes.Brought{Branch: "next", Commit: "def"}}, nil
}
func (merges) Copy(context.Context, lanes.Project, lanes.Worker) (string, string, error) {
	return "/copy", "", nil
}

func TestAnItemGetsOneWorkerAndOnlyWhereOneCanBuild(t *testing.T) {
	for name, c := range map[string]struct {
		missing string
		on      []string
		refused bool
	}{"free": {}, "cannot be built": {missing: "Windows", refused: true}, "one is at it": {on: []string{"1"}, refused: true}} {
		kept := &shelf{lane: lanes.Lane{Missing: c.missing}, workers: []lanes.Worker{ready("1")}}
		started, err := usecases.NewStartWorkerUseCase(kept, &crew{on: c.on}, lanes.Agents{agent{}}, nil).Execute(usecases.StartWorkerInput{Project: harbor, Item: "001-crane"})
		if err != nil || (started.Refusal != "") != c.refused {
			t.Errorf("%s: %+v, %v", name, started, err)
		}
	}
}

func TestAnItemWithSomethingLeftIsDoneOnlyOnceCheckedAndIn(t *testing.T) {
	kept := &shelf{workers: []lanes.Worker{ready("1", "Windows")}}
	brought, err := usecases.NewBringInWorkUseCase(kept, &crew{}, merges{}, &servers{}).Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: "1"})
	if err != nil || brought.Merged.Brought.Commit == "" || brought.Done != nil {
		t.Errorf("brought in unchecked: %+v, %v", brought, err)
	}
	done, err := usecases.NewConfirmCheckUseCase(kept).Execute(usecases.ConfirmCheckInput{Project: harbor, ID: "1"})
	if err != nil || done == nil || done.Item != "001-crane" || !kept.workers[0].Checked {
		t.Errorf("checked: %+v, %v", done, err)
	}
	again, err := usecases.NewBringInWorkUseCase(kept, &crew{}, merges{}, &servers{}).Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: "1"})
	if err != nil || again.Merged.Refusal == "" {
		t.Errorf("brought in twice: %+v, %v", again, err)
	}
}

// A new worker would hide what is left to check of the one before.
func TestNoWorkerTakesOverWhatWaitsInTheProject(t *testing.T) {
	kept := &shelf{workers: []lanes.Worker{ready("1", "Windows")}}
	kept.workers[0].Brought.Commit = "def"
	give := usecases.NewStartWorkerUseCase(kept, &crew{}, lanes.Agents{agent{}}, nil)
	if started, err := give.Execute(usecases.StartWorkerInput{Project: harbor, Item: "001-crane"}); err != nil || started.Refusal == "" {
		t.Errorf("unchecked: %+v, %v", started, err)
	}
	if started, err := give.Execute(usecases.StartWorkerInput{Project: harbor, Item: "002-rope"}); err != nil || started.Refusal != "" {
		t.Errorf("another item: %+v, %v", started, err)
	}
	kept.workers[0].Checked = true
	if started, err := give.Execute(usecases.StartWorkerInput{Project: harbor, Item: "001-crane"}); err != nil || started.Refusal != "" {
		t.Errorf("checked: %+v, %v", started, err)
	}
}

func TestOnlyFinishedWorkIsCopied(t *testing.T) {
	kept := &shelf{workers: []lanes.Worker{ready("1"), {ID: "2", State: lanes.Working, Made: "abc"}}}
	copies := usecases.NewCopyWorkUseCase(kept, merges{})
	for id, refused := range map[string]bool{"1": false, "2": true} {
		refusal, err := copies.Execute(t.Context(), usecases.CopyWorkInput{Project: harbor, ID: id})
		if err != nil || (refusal != "") != refused {
			t.Errorf("worker %s: %q, %v", id, refusal, err)
		}
	}
	if kept.workers[0].Copy != "/copy" {
		t.Errorf("it is at %q", kept.workers[0].Copy)
	}
}

func TestAWorkerWhoseQbsIsGoneIsNotAtWork(t *testing.T) {
	working := lanes.Worker{ID: "1", Item: "001-crane", State: lanes.Working}
	kept := &shelf{workers: []lanes.Worker{working}}
	shown, err := usecases.NewShowItemUseCase(kept, &crew{}).Execute(usecases.ShowItemInput{Project: harbor, Item: "001-crane"})
	if err != nil || shown.Worker.State != lanes.Failed {
		t.Errorf("the item shows %+v, %v", shown.Worker, err)
	}
	kept = &shelf{workers: []lanes.Worker{ready("0"), working}}
	lane, err := usecases.NewShowLaneUseCase(kept, &crew{on: []string{"1"}}, oneRoom()).Execute(t.Context(), harbor)
	if err != nil || len(lane.Workers) != 1 || lane.Workers[0].ID != "1" || lane.Workers[0].State != lanes.Working || lane.Sandboxes != 1 {
		t.Errorf("the lane shows %+v, %v", lane, err)
	}
}

// The page looks again until then: the item changes only once the sandbox is closed.
func TestAnItemSaysThatItsWorkersSandboxIsStillClosing(t *testing.T) {
	kept := &shelf{workers: []lanes.Worker{{ID: "1", Item: "001-crane", State: lanes.Finished}}}
	for closing, shift := range map[bool]*crew{true: {on: []string{"1"}}, false: {}} {
		shown, err := usecases.NewShowItemUseCase(kept, shift).Execute(usecases.ShowItemInput{Project: harbor, Item: "001-crane"})
		if err != nil || shown.Closing != closing {
			t.Errorf("closing is %v, not %v, %v", shown.Closing, closing, err)
		}
	}
}

func TestClearingALaneRemovesItsSandboxesAndCopies(t *testing.T) {
	kept := &shelf{workers: []lanes.Worker{{ID: "1", Copy: "/copy"}}}
	there := oneRoom()
	if err := usecases.NewClearLaneUseCase(kept, &crew{on: []string{"1"}}, &bells{}, there, &servers{}, &stages{}).Execute(t.Context(), harbor); err != nil {
		t.Fatal(err)
	}
	if len(there.kept) != 0 || kept.workers[0].Copy != "" {
		t.Errorf("there are still %v and %q", there.kept, kept.workers[0].Copy)
	}
}

func TestTidyingStopsWhatNobodyUsesAndRemovesWhatHasNoProject(t *testing.T) {
	for name, c := range map[string]struct {
		folder string
		on     []string
		talks  bool
		gone   bool
		left   map[string]bool
	}{
		"left running":        {folder: "/work", left: map[string]bool{harbor.Sandbox(1): false}},
		"at work":             {folder: "/work", on: []string{"1"}, left: map[string]bool{harbor.Sandbox(1): true}},
		"its chat is open":    {folder: "/work", talks: true, left: map[string]bool{harbor.Sandbox(1): true}},
		"of another folder":   {folder: "/other", left: map[string]bool{harbor.Sandbox(1): true}},
		"its project is gone": {folder: "/work", gone: true, left: map[string]bool{}},
	} {
		there := oneRoom()
		if err := usecases.NewTidyLanesUseCase(&shelf{gone: c.gone}, &crew{on: c.on}, &bells{open: c.talks}, merges{}, there, &booth{}).Execute(t.Context(), c.folder); err != nil {
			t.Fatal(err)
		}
		if len(there.kept) != len(c.left) || there.kept[harbor.Sandbox(1)] != c.left[harbor.Sandbox(1)] {
			t.Errorf("%s: there are %v", name, there.kept)
		}
	}
}

// spoilt cannot be read for one project.
type spoilt struct{ *shelf }

func (s spoilt) Lane(project lanes.Project) (lanes.Lane, error) {
	if project.Name == "spoilt" {
		return lanes.Lane{}, errors.New("no such luck")
	}
	return s.lane, nil
}

func TestALaneThatCannotBeReadHidesNoOther(t *testing.T) {
	kept := &shelf{workers: []lanes.Worker{ready("1", "Windows")}}
	kept.chat.Say("Hello", 0)
	kept.chat.Ask("Which?", []string{"a", "b"})
	all := usecases.NewShowLanesUseCase(spoilt{kept}, &crew{}, &bells{}).Execute([]lanes.Project{{Name: "spoilt"}, harbor})
	if len(all) != 2 || all[0].Problem == nil || all[1].Problem != nil || len(all[1].Workers) != 1 || all[1].Chat.Question.Text != "Which?" || all[1].Chat.Last.Text != "Hello" {
		t.Errorf("the lanes show %+v", all)
	}
}
