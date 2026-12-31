package usecases_test

import (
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
	for range 20 {
		kept, shift := &lanefiles.Folder{Dir: filepath.Join(t.TempDir(), "lanes")}, &lanefiles.Shift{}
		start := usecases.NewStartWorkerUseCase(kept, shift, agent{}, opens{"001-crane", "002-rope"})
		var started atomic.Int32
		var both sync.WaitGroup
		for _, item := range []string{"001-crane", "002-rope"} {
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
		got, err := usecases.NewStartWorkerUseCase(kept, &crew{}, agent{}, opens{"001-crane", "002-rope"}).Execute(usecases.StartWorkerInput{Project: harbor, Item: "002-rope", ByChat: byChat})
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

func TestAListGoesOnWithoutTheWorkerThatTheUserStopped(t *testing.T) {
	for stopped, woken := range map[bool]int{false: 1, true: 0} {
		r, calls := &room{told: make(chan struct{})}, &bells{}
		kept := &shelf{workers: []lanes.Worker{{ID: "1", Item: "001-crane", State: lanes.Working, ByChat: true}}, chat: lanes.Chat{List: workingThrough("001-crane", "002-rope")}}
		kept.chat.List.Stopped = stopped
		if _, err := usecases.NewRunWorkerUseCase(kept, always{stop: true}, calls, gitless{}, r, noDesk{}, stoppable{agent{room: r}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
			t.Fatal(err)
		}
		if kept.workers[0].State != lanes.Stopped || calls.woken != woken {
			t.Errorf("the list is stopped %v, and the chat was woken %d times", stopped, calls.woken)
		}
	}
}

func TestStoppingEverythingStopsTheListToo(t *testing.T) {
	for name, stop := range map[string]func(*shelf) error{
		"all": func(kept *shelf) error {
			return usecases.NewStopLanesUseCase(kept, &crew{}, &bells{}).Execute([]lanes.Project{harbor})
		},
		"the chat": func(kept *shelf) error { return usecases.NewStopChatUseCase(kept, &bells{busy: true}).Execute(harbor) },
		"leave it": func(kept *shelf) error { return usecases.NewLeaveCutOffUseCase(kept).Execute(harbor) },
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
