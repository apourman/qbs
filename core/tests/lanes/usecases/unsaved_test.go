package usecases_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

var noMemory = errors.New("there is no memory to start it")

// holding is a room whose sandbox has work that is not saved. did is what happened to it.
type holding struct {
	*room
	kept   map[string]bool
	starts error
	did    []string
}

func (h *holding) Kept(context.Context) (map[string]bool, error) { return h.kept, nil }
func (h *holding) Again(context.Context, string) error {
	if h.starts == nil {
		h.did = append(h.did, "start as it is")
	}
	return h.starts
}
func (h *holding) Close(context.Context, string) error { return nil }
func (h *holding) Forget(lanes.Project) error          { return nil }
func (h *holding) Remove(_ context.Context, name string) error {
	delete(h.kept, name)
	return nil
}
func (h *holding) Put(ctx context.Context, name string, bundle io.Reader) error {
	h.did = append(h.did, "put")
	return h.room.Put(ctx, name, bundle)
}
func (h *holding) Take(ctx context.Context, name, base string, bundle io.Writer) error {
	if h.lost == nil {
		h.did = append(h.did, "take")
	}
	if h.watching == nil {
		h.watching = ctx
	}
	return h.room.Take(ctx, name, base, bundle)
}

func holds(starts, lost error) *holding {
	return &holding{room: &room{told: make(chan struct{}), lost: lost, there: true}, starts: starts, kept: map[string]bool{harbor.Sandbox(1): false}}
}

// killed is a worker of a qbs that ended before it did.
func killed() lanes.Worker {
	return lanes.Worker{ID: "1", Item: "001-crane", Title: "A crane", State: lanes.Working, Session: "s", Sandbox: harbor.Sandbox(1), From: lanes.Start{Branch: "next", Commit: "abc"}}
}

func tidy(t *testing.T, kept *shelf, there *holding) {
	t.Helper()
	// Its error is logged, and is no matter here.
	_ = usecases.NewTidyLanesUseCase(kept, &crew{}, &bells{}, gitless{}, there, &booth{}).Execute(t.Context(), "/work")
}

func TestWhatAKilledQbsLeftIsKeptWhenItCannotBeSaved(t *testing.T) {
	for name, there := range map[string]*holding{"it does not start": holds(noMemory, nil), "the work does not come out": holds(nil, noMemory)} {
		kept := &shelf{workers: []lanes.Worker{killed()}}
		tidy(t, kept, there)
		if w := kept.workers[0]; w.Sandbox != harbor.Sandbox(1) || !w.CutOff() {
			t.Errorf("%s: it is %+v", name, w)
		}
		// The next qbs tries again, also after the user left it.
		kept.workers[0].Leave()
		there.starts, there.lost = nil, nil
		tidy(t, kept, there)
		if w := kept.workers[0]; w.Sandbox != "" || w.Made != "made" || w.State != lanes.Stopped {
			t.Errorf("%s: at the next start it is %+v", name, w)
		}
	}
}

func TestASandboxWithUnsavedWorkStaysWhenItsProjectIsGone(t *testing.T) {
	there := holds(nil, nil)
	tidy(t, &shelf{gone: true, workers: []lanes.Worker{killed()}}, there)
	if _, ok := there.kept[harbor.Sandbox(1)]; !ok {
		t.Error("its sandbox was removed")
	}
}

func TestWorkThatCannotBeSavedWhileQbsClosesIsInterrupted(t *testing.T) {
	r := &room{told: make(chan struct{}), lost: noMemory}
	kept := &shelf{workers: []lanes.Worker{{ID: "1", Item: "001-crane", State: lanes.Working}}}
	if _, err := usecases.NewRunWorkerUseCase(kept, closes{}, &bells{}, gitless{}, r, noDesk{}, lanes.Agents{stoppable{agent{room: r}}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if w := kept.workers[0]; !w.CutOff() || w.Sandbox != harbor.Sandbox(1) {
		t.Errorf("it is %+v", w)
	}
}

func TestCarryingOnSavesWhatIsInTheSandboxBeforeItCopiesTheProjectIn(t *testing.T) {
	for name, c := range map[string]struct {
		starts, lost error
		did          []string
		held         string
	}{
		"saved":                      {did: []string{"start as it is", "take", "put", "take"}},
		"it does not start":          {starts: noMemory, held: harbor.Sandbox(1)},
		"the work does not come out": {lost: noMemory, did: []string{"start as it is"}, held: harbor.Sandbox(1)},
	} {
		there := holds(c.starts, c.lost)
		worker := killed()
		kept := &shelf{workers: []lanes.Worker{worker}}
		if _, err := usecases.NewRunWorkerUseCase(kept, always{}, &bells{}, gitless{}, there, noDesk{}, lanes.Agents{agent{room: there.room}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
			t.Fatal(err)
		}
		if w := kept.workers[0]; w.Sandbox != c.held || !slices.Equal(there.did, c.did) || (w.State == lanes.Failed) != (c.held != "") {
			t.Errorf("%s: the sandbox saw %q, and the worker is %+v", name, there.did, w)
		}
	}
}

// A page shows the workers of a killed qbs as interrupted before anything wrote that.
func TestLeaveItHoldsBeforeWhatAKilledQbsLeftIsSaved(t *testing.T) {
	made := killed()
	made.ID, made.Item, made.Made = "2", "002-rope", "abc"
	older := killed()
	older.ID, older.Item, older.Sandbox = "3", "003-sail", ""
	newer := lanes.Worker{ID: "4", Item: "003-sail", State: lanes.Finished, Made: "abc"}
	kept := &shelf{workers: []lanes.Worker{killed(), made, older, newer}}
	ended, err := usecases.NewLeaveCutOffUseCase(kept, &crew{}).Execute(harbor)
	if err != nil || !slices.Equal(ended, []lanes.WorkerEnded{{Item: "001-crane"}}) {
		t.Errorf("over with their items are %v, %v", ended, err)
	}
	for _, w := range kept.workers[:3] {
		if w.State != lanes.Stopped {
			t.Errorf("it is left as %+v", w)
		}
	}
	// What is in its sandbox is saved all the same.
	there := holds(nil, nil)
	tidy(t, kept, there)
	if w := kept.workers[0]; w.State != lanes.Stopped || w.Sandbox != "" || w.Made != "made" || len(kept.chat.Unheard) != 0 {
		t.Errorf("after that it is %+v, and the chat is told %q", w, kept.chat.Unheard)
	}
}

func TestClearingALaneSaysWhatItLosesAndThenHoldsNoSandbox(t *testing.T) {
	failed := killed()
	failed.Lost()
	kept := &shelf{workers: []lanes.Worker{failed}}
	there := holds(nil, nil)
	if shown, err := usecases.NewShowLaneUseCase(kept, &crew{}, there).Execute(t.Context(), harbor); err != nil || !shown.Unsaved {
		t.Errorf("the lane shows %+v, %v", shown, err)
	}
	if err := usecases.NewClearLaneUseCase(kept, &crew{}, &bells{}, there, &servers{}, &stages{}).Execute(t.Context(), harbor); err != nil {
		t.Fatal(err)
	}
	if w := kept.workers[0]; w.Sandbox != "" || len(there.kept) != 0 {
		t.Errorf("it names %q, and there are %v", w.Sandbox, there.kept)
	}
}

// unlisted cannot say which sandboxes there are.
type unlisted struct{ *holding }

func (unlisted) Kept(context.Context) (map[string]bool, error) { return nil, noMemory }

func TestWorkThatMayStillBeThereIsNeitherForgottenNorLeftBehind(t *testing.T) {
	failed := killed()
	failed.Lost()
	failed.Made, failed.Checked = "abc", true
	kept := &shelf{workers: []lanes.Worker{failed}}
	_ = usecases.NewClearLaneUseCase(kept, &crew{}, &bells{}, unlisted{holds(nil, nil)}, &servers{}, &stages{}).Execute(t.Context(), harbor)
	if kept.workers[0].Sandbox == "" {
		t.Error("its sandbox is forgotten")
	}
	if refusal := kept.workers[0].Refusal(); refusal == "" {
		t.Error("its earlier work can be brought in")
	}
	// What comes out later was not looked at.
	tidy(t, kept, holds(nil, nil))
	if w := kept.workers[0]; w.Checked || w.Made != "made" || w.Refusal() != "" {
		t.Errorf("after it is saved: %+v", w)
	}
}
