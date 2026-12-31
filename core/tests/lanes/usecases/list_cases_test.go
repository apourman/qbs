package usecases_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// opens is a backlog whose items are all open.
type opens []string

func (o opens) Standings() (map[string]lanes.Standing, error) {
	all := map[string]lanes.Standing{}
	for _, item := range o {
		all[item] = lanes.Standing{Title: item, Status: "open"}
	}
	return all, nil
}

func (crew) Full() bool { return false }

func workingThrough(items ...string) lanes.List {
	var list lanes.List
	for _, item := range items {
		list.Items = append(list.Items, lanes.Listed{Item: item, Title: item, Touches: []string{item}})
	}
	return list
}

// Claude may ask for several workers in one breath.
func TestTwoItemsWithTheSameFilesThatAreStartedAtOnce(t *testing.T) {
	for i := range 20 {
		second := []string{"001-crane", "002-rope"}[i%2] // or the same item twice
		kept, shift := &lanefiles.Folder{Dir: filepath.Join(t.TempDir(), "lanes")}, &lanefiles.Shift{}
		start := usecases.NewStartWorkerUseCase(kept, shift, lanes.Agents{agent{}}, opens{"001-crane", "002-rope"})
		var started atomic.Int32
		var both sync.WaitGroup
		for _, item := range []string{"001-crane", second} {
			both.Go(func() {
				got, err := start.Execute(usecases.StartWorkerInput{Project: harbor, Item: item, ByChat: true, Touches: []string{"main.go"}})
				if err != nil {
					t.Error(err)
				}
				if got.Worker.ID != "" {
					started.Add(1)
				}
			})
		}
		if both.Wait(); started.Load() != 1 {
			t.Fatalf("%d of them started", started.Load())
		}
	}
}

// The user's own click is not held up by what the chat works through.
func TestTheUserGivesAnyItemToAWorker(t *testing.T) {
	kept := &shelf{chat: lanes.Chat{List: workingThrough("001-crane", "002-rope")}}
	kept.chat.List.Stopped = true
	for byChat, refused := range map[bool]bool{true: true, false: false} {
		got, err := usecases.NewStartWorkerUseCase(kept, &crew{}, lanes.Agents{agent{}}, opens{"001-crane", "002-rope"}).Execute(usecases.StartWorkerInput{Project: harbor, Item: "002-rope", ByChat: byChat})
		if err != nil || (got.Refusal != "") != refused {
			t.Errorf("by the chat %v: %+v, %v", byChat, got, err)
		}
	}
}

func TestAWorkerThatEndedIsNotSentBackToFilesThatAnotherIsAt(t *testing.T) {
	kept := &shelf{chat: lanes.Chat{List: workingThrough("001-crane", "002-rope")}, workers: []lanes.Worker{
		{ID: "1", Item: "001-crane", State: lanes.Failed, From: lanes.Start{Commit: "abc"}}, {ID: "2", Item: "002-rope", State: lanes.Working}}}
	kept.chat.List.Items[1].Touches = []string{"."}
	tell := usecases.NewTellWorkerUseCase(kept, &crew{on: []string{"2"}}, opens{"001-crane", "002-rope"})
	if told, err := tell.Execute(usecases.TellWorkerInput{Project: harbor, ID: "1", Message: "Go on"}); err != nil || !strings.Contains(told.Refusal, "same files as 002") {
		t.Errorf("%+v, %v", told, err)
	}
	if told, err := tell.Execute(usecases.TellWorkerInput{Project: harbor, ID: "2", Message: "Blue"}); err != nil || told.Refusal != "" {
		t.Errorf("the one at work: %+v, %v", told, err)
	}
}

func TestTheChatHearsOfTheEndOfWhoeverBuildsAnItemOfItsList(t *testing.T) {
	for name, c := range map[string]struct {
		list  lanes.List
		stop  bool
		woken int
	}{
		"the user gave it to a worker": {workingThrough("001-crane"), false, 1},
		"it is not on the list":        {workingThrough("002-rope"), false, 0},
		// They know, and the page offers to go on.
		"the user stopped it": {workingThrough("001-crane"), true, 0},
	} {
		r, calls := &room{told: make(chan struct{})}, &bells{}
		var who lanes.Agent = agent{room: r}
		if c.stop {
			who = stoppable{agent{room: r}}
		}
		kept := &shelf{workers: []lanes.Worker{{ID: "1", Item: "001-crane", State: lanes.Working}}, chat: lanes.Chat{List: c.list}}
		if _, err := usecases.NewRunWorkerUseCase(kept, always{stop: c.stop}, calls, gitless{}, r, noDesk{}, lanes.Agents{who}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
			t.Fatal(err)
		}
		if calls.woken != c.woken {
			t.Errorf("%s: the chat was woken %d times", name, calls.woken)
		}
	}
}

func change(t *testing.T, kept *shelf, shift *crew, what usecases.ListChange, item string) (left string, woken int) {
	t.Helper()
	calls := &bells{}
	left, _, err := usecases.NewChangeListUseCase(kept, shift, calls, opens{"001-crane", "002-rope", "003-mast"}).Execute(usecases.ChangeListInput{Project: harbor, Change: what, Item: item})
	if err != nil {
		t.Fatal(err)
	}
	return left, calls.woken
}

func TestTakingAnItemOutLeavesItAndTheListGoesOn(t *testing.T) {
	for name, c := range map[string]struct {
		worker lanes.Worker
		on     []string
		left   string
		woken  int
	}{
		"nobody was at it":       {on: []string{"2"}},
		"a worker was at it":     {worker: lanes.Worker{ID: "1", State: lanes.Working}, on: []string{"1"}, woken: 1},
		"its work waits":         {worker: lanes.Worker{ID: "1", State: lanes.Finished, Made: "abc"}, left: "1", woken: 1},
		"its work was cut off":   {worker: lanes.Worker{ID: "1", State: lanes.Failed, Trouble: lanes.ErrClosing}, woken: 1},
		"another is still at it": {worker: lanes.Worker{ID: "1", State: lanes.Finished, Made: "abc"}, on: []string{"2"}, left: "1"},
	} {
		kept, shift := &shelf{chat: lanes.Chat{List: workingThrough("001-crane", "002-rope", "003-mast")}}, &crew{on: c.on}
		kept.workers = []lanes.Worker{{ID: "2", Item: "002-rope", State: lanes.Finished, Made: "x", Brought: lanes.Brought{Commit: "y"}}}
		if len(c.on) > 0 && c.on[0] == "2" {
			kept.workers[0] = lanes.Worker{ID: "2", Item: "002-rope", State: lanes.Working}
		}
		if c.worker.ID != "" {
			c.worker.Item = "001-crane"
			kept.workers = append(kept.workers, c.worker)
		}
		left, woken := change(t, kept, shift, usecases.TakeOut, "001-crane")
		if left != c.left || woken != c.woken || !kept.chat.List.Items[0].Out || shift.On(harbor, "1") {
			t.Errorf("%s: worker %q left something, the chat was woken %d times, and the list is %+v", name, left, woken, kept.chat.List)
		}
		if w := kept.workers[len(kept.workers)-1]; w.CutOff() {
			t.Errorf("%s: it goes on at Carry on", name)
		}
	}
}

func TestTheUserChangesTheList(t *testing.T) {
	kept := &shelf{chat: lanes.Chat{List: workingThrough("001-crane", "002-rope")}}
	if _, woken := change(t, kept, &crew{}, usecases.StopList, ""); !kept.chat.List.Stopped || woken != 0 {
		t.Errorf("stopped: %+v, woken %d times", kept.chat.List, woken)
	}
	change(t, kept, &crew{}, usecases.MoveUp, "002-rope")
	change(t, kept, &crew{}, usecases.TakeOut, "001-crane")
	if _, woken := change(t, kept, &crew{}, usecases.PutBack, "001-crane"); kept.chat.List.Items[0].Item != "002-rope" || kept.chat.List.Items[1].Out || woken != 0 {
		t.Errorf("changed while it is stopped: %+v, woken %d times", kept.chat.List, woken)
	}
	if _, woken := change(t, kept, &crew{}, usecases.GoOnList, ""); kept.chat.List.Stopped || woken != 1 {
		t.Errorf("going on: %+v, woken %d times", kept.chat.List, woken)
	}
	for _, what := range []usecases.ListChange{usecases.MoveUp, usecases.TakeOut, usecases.PutBack} {
		change(t, kept, &crew{}, what, "") // a request that names no item
		change(t, kept, &crew{}, what, "009-gone")
	}
	if change(t, kept, &crew{}, usecases.ClearList, ""); len(kept.chat.List.Items) != 0 {
		t.Errorf("cleared: %+v", kept.chat.List)
	}
}

func TestWhatTheChatPutsOnItsListAndLeaves(t *testing.T) {
	kept := &shelf{}
	backlog := opens{"001-crane", "002-rope"}
	put := func(in usecases.PutOnListInput) string {
		t.Helper()
		in.Project = harbor
		refusal, err := usecases.NewPutOnListUseCase(kept, &crew{}, backlog).Execute(in)
		if err != nil {
			t.Fatal(err)
		}
		return refusal
	}
	leave := func(item, why string) string {
		t.Helper()
		refusal, err := usecases.NewGiveUpItemUseCase(kept, &crew{}, backlog).Execute(usecases.GiveUpItemInput{Project: harbor, Item: item, Why: why})
		if err != nil {
			t.Fatal(err)
		}
		return refusal
	}
	both := []lanes.Listed{{Item: "001-crane"}, {Item: "002-rope"}, {Item: "001-crane"}}
	if refusal := put(usecases.PutOnListInput{Items: both}); refusal != "" || len(kept.chat.List.Items) != 2 {
		t.Errorf("it is %+v, %q", kept.chat.List, refusal)
	}
	if leave("001-crane", " ") == "" || leave("009-gone", "x") == "" || leave("001-crane", "It needs a key.") != "" || leave("001-crane", "Again") == "" {
		t.Errorf("what it left: %+v", kept.chat.List)
	}
	if refusal := put(usecases.PutOnListInput{Stop: true}); refusal != "" || !kept.chat.List.Stopped {
		t.Errorf("the user told it to stop: %+v, %q", kept.chat.List, refusal)
	}
	// Leaving all of it would make room for a new list, which nobody stopped.
	if leave("002-rope", "x") == "" {
		t.Error("it left an item of a list that is stopped")
	}
	kept.lane.Missing = "Windows"
	if put(usecases.PutOnListInput{Items: both}) == "" {
		t.Error("a project that cannot be built has a list")
	}
}

func TestTheChatDoesNotTakeUpWhatTheUserTookOut(t *testing.T) {
	work := ready("1")
	work.Tried = true
	kept := &shelf{chat: lanes.Chat{List: workingThrough("001-crane")}, workers: []lanes.Worker{work}}
	kept.chat.List.Items[0].Out = true
	for byChat, refused := range map[bool]bool{true: true, false: false} {
		brought, err := usecases.NewBringInWorkUseCase(kept, &crew{}, merges{}, &servers{}).Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: "1", ByChat: byChat})
		if err != nil || (brought.Merged.Refusal != "") != refused {
			t.Errorf("brought in by the chat %v: %+v, %v", byChat, brought, err)
		}
		kept.workers[0] = work
	}
	if told, err := usecases.NewTellWorkerUseCase(kept, &crew{}, opens{"001-crane"}).Execute(usecases.TellWorkerInput{Project: harbor, ID: "1", Message: "Go on"}); err != nil || told.Refusal == "" {
		t.Errorf("told to go on: %+v, %v", told, err)
	}
}

// A chat names workers as it likes, and one of a name that qbs uses itself must not hold it up.
func TestAWorkerThatIsNoneHoldsUpNothing(t *testing.T) {
	kept, shift := &lanefiles.Folder{Dir: filepath.Join(t.TempDir(), "lanes")}, &lanefiles.Shift{}
	if _, err := usecases.NewTellWorkerUseCase(kept, shift, opens{}).Execute(usecases.TellWorkerInput{Project: harbor, ID: "list", Message: "x"}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("it is told %v", err)
	}
	if _, err := usecases.NewBringInWorkUseCase(kept, shift, merges{}, &servers{}).Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: "list", ByChat: true}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("it is brought in with %v", err)
	}
	if _, err := usecases.NewPutOnListUseCase(kept, shift, opens{}).Execute(usecases.PutOnListInput{Project: harbor}); err != nil {
		t.Error(err)
	}
}

func TestStoppingEverythingStopsTheListToo(t *testing.T) {
	for name, stop := range map[string]func(*shelf) error{
		"all": func(kept *shelf) error {
			return usecases.NewStopLanesUseCase(kept, &crew{}, &bells{}, &servers{}).Execute([]lanes.Project{harbor})
		},
		"the chat": func(kept *shelf) error { return usecases.NewStopChatUseCase(kept, &bells{busy: true}).Execute(harbor) },
		"leave it": func(kept *shelf) error {
			kept.chat.Trouble = lanes.ErrClosing
			_, err := usecases.NewLeaveCutOffUseCase(kept, &crew{}).Execute(harbor)
			return err
		},
	} {
		kept := &shelf{chat: lanes.Chat{List: workingThrough("001-crane")}}
		if err := stop(kept); err != nil || !kept.chat.List.Stopped {
			t.Errorf("%s: %+v, %v", name, kept.chat.List, err)
		}
	}
}

// Each answer of the chat uses the user's plan.
func TestTheChatIsRemindedOnlyOfWhatCanGoOn(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*lanes.Chat)
		woken  int
	}{
		"one can start":              {func(*lanes.Chat) {}, 1},
		"there is no list":           {func(c *lanes.Chat) { c.List = lanes.List{} }, 0},
		"the user stopped it":        {func(c *lanes.Chat) { c.List.Stopped = true }, 0},
		"all of it is over":          {func(c *lanes.Chat) { c.List.Items[0].Out = true }, 0},
		"the chat waits to carry on": {func(c *lanes.Chat) { c.Trouble = lanes.ErrClosing }, 0},
	} {
		kept, calls := &shelf{chat: lanes.Chat{List: workingThrough("001-crane")}}, &bells{}
		c.change(&kept.chat)
		if err := usecases.NewRemindOfListUseCase(kept, &crew{}, calls, opens{"001-crane"}).Execute(harbor); err != nil || calls.woken != c.woken {
			t.Errorf("%s: it was woken %d times, %v", name, calls.woken, err)
		}
	}
}
