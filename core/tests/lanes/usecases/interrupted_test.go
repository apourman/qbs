package usecases_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// quietly is an agent that takes its task, says something after a while and nothing more.
type quietly struct {
	agent
	speaks, ends time.Duration
}

func (q quietly) Work(ctx context.Context, _ string, talk lanes.Talk) error {
	talk.Listen()
	talk.Heard(lanes.Heard{Session: "s"})
	talk.Heard(lanes.Heard{Took: true})
	time.Sleep(q.speaks)
	talk.Heard(lanes.Heard{})
	select {
	case <-time.After(q.ends):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestTheChatHearsOfASilentWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		kept, calls := &shelf{workers: []lanes.Worker{{ID: "1", Title: "A crane", State: lanes.Working}}}, &bells{}
		r := &room{told: make(chan struct{})}
		// It speaks just in time, and is then silent for ten minutes: said after three and nine.
		if _, err := usecases.NewRunWorkerUseCase(kept, always{}, calls, gitless{}, r, noDesk{}, lanes.Agents{quietly{agent{room: r}, 2 * time.Minute, 10 * time.Minute}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
			t.Fatal(err)
		}
		var silent []string
		for _, entry := range kept.chat.Entries {
			if strings.HasPrefix(entry.Text, "Silent") {
				silent = append(silent, entry.Text)
			}
		}
		if !slices.Equal(silent, []string{"Silent for 3 minutes: A crane", "Silent for 9 minutes: A crane"}) || calls.woken != 3 {
			t.Errorf("the user sees %q, and the chat was woken %d times, once for the end", silent, calls.woken)
		}
		if told := strings.Join(kept.chat.Unheard, "\n"); !strings.Contains(told, "end_command") || !strings.Contains(told, "Worker 1 ended") {
			t.Errorf("the chat is told %s", told)
		}
	})
}

// crowded is a room that this computer has no memory for the first times.
type crowded struct {
	*room
	refuses int
	seen    func()
}

func (c *crowded) Open(ctx context.Context, project lanes.Project, agent, name string) (lanes.Given, error) {
	if c.refuses--; c.refuses >= 0 {
		c.seen()
		return lanes.Given{}, shared.NoRoom("Only 1 GB is free now.")
	}
	return c.room.Open(ctx, project, agent, name)
}

func TestAWorkerWaitsForFreeMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		kept := &memory{worker: lanes.Worker{ID: "1", State: lanes.Working, Started: time.Now()}}
		waited := false
		r := &crowded{room: &room{told: make(chan struct{}), there: true}, refuses: 3, seen: func() { waited = waited || kept.worker.Waiting }}
		if _, err := usecases.NewRunWorkerUseCase(kept, always{}, &bells{}, gitless{}, r, noDesk{}, lanes.Agents{agent{room: r.room}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
			t.Fatal(err)
		}
		if w := kept.worker; !waited || w.State != lanes.Finished || w.Waiting || !strings.Contains(steps(w), "Waiting for free memory. Only 1 GB is free now.") {
			t.Errorf("it waited: %v, and is %+v", waited, w)
		}
		if took := kept.worker.Ended.Sub(kept.worker.Started); took > time.Second {
			t.Errorf("the time it waited counts as work: %s", took)
		}
	})
}

func steps(w lanes.Worker) (said string) {
	for _, step := range w.Steps {
		said += step.Text + "\n"
	}
	return said
}

// closes is a Shift whose qbs closes while its worker works.
type closes struct{ lanes.Shift }

func (closes) Full() bool { return false }
func (closes) Work(project lanes.Project, _, _ string) lanes.Turn {
	ctx, stop := context.WithCancelCause(context.Background())
	time.AfterFunc(20*time.Millisecond, func() { stop(lanes.ErrClosing) })
	return lanes.Turn{Ctx: ctx, Sandbox: project.Sandbox(1), End: func() { stop(nil) }}
}

func TestWorkThatWasCutOffGoesOnWhenTheUserSaysSo(t *testing.T) {
	until := time.Now().Add(time.Hour)
	for name, c := range map[string]struct {
		shift lanes.Shift
		agent func(*room) lanes.Agent
		until time.Time
	}{
		"qbs was closed":      {closes{}, func(r *room) lanes.Agent { return stoppable{agent{room: r}} }, time.Time{}},
		"the plan is used up": {always{}, func(r *room) lanes.Agent { return agent{room: r, ends: lanes.UsedUp("Claude", until)} }, until},
	} {
		r, calls := &room{told: make(chan struct{})}, &bells{}
		kept := &shelf{workers: []lanes.Worker{{ID: "1", Item: "001-crane", Title: "A crane", State: lanes.Working, Session: "s"}}}
		ended, err := usecases.NewRunWorkerUseCase(kept, c.shift, calls, gitless{}, r, noDesk{}, lanes.Agents{c.agent(r)}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"})
		if err != nil {
			t.Fatal(err)
		}
		w := kept.workers[0]
		if !w.CutOff() || w.Trouble.Until != c.until || w.Made == "" || w.Sandbox != "" || ended != nil {
			t.Errorf("%s: it is %+v, and its item is over: %v", name, w, ended)
		}
		// The chat would be cut off by the same, so it hears of it later.
		if calls.woken != 0 || len(kept.chat.Unheard) != 1 || !strings.Contains(kept.chat.Unheard[0], "Worker 1 was interrupted. "+w.Trouble.Text) {
			t.Errorf("%s: the chat was woken %d times, and is told %q", name, calls.woken, kept.chat.Unheard)
		}
		shift := &crew{}
		if cut, err := usecases.NewShowCutOffUseCase(kept, shift).Execute(harbor); err != nil || !slices.Equal(cut.Workers, []string{"1"}) || cut.Chat {
			t.Errorf("%s: what was cut off is %+v, %v", name, cut, err)
		}
		told, err := usecases.NewTellWorkerUseCase(kept, shift, nil).Execute(usecases.TellWorkerInput{Project: harbor, ID: "1", CarryOn: true})
		if w := kept.workers[0]; err != nil || !told.Again || told.Refusal != "" || w.State != lanes.Working || w.CutOff() || len(w.Unheard) != 1 || w.Made == "" {
			t.Errorf("%s: carrying on: %+v, %v, and it is %+v", name, told, err, w)
		}
		if told, _ := usecases.NewTellWorkerUseCase(kept, shift, nil).Execute(usecases.TellWorkerInput{Project: harbor, ID: "1", CarryOn: true}); told.Refusal == "" {
			t.Errorf("%s: it carries on twice", name)
		}
	}
}

func TestOnlyUnfinishedWorkCarriesOn(t *testing.T) {
	done, brought, never := ready("1"), ready("2"), lanes.Worker{ID: "3", State: lanes.Stopped, Task: "Build"}
	brought.Item, brought.State, brought.Brought.Commit = "002-rope", lanes.Stopped, "def"
	kept := &shelf{workers: []lanes.Worker{done, brought, never}}
	for id, refused := range map[string]bool{"1": true, "2": true, "3": false} {
		told, err := usecases.NewTellWorkerUseCase(kept, &crew{}, nil).Execute(usecases.TellWorkerInput{Project: harbor, ID: id, CarryOn: true})
		if err != nil || (told.Refusal != "") != refused {
			t.Errorf("worker %s: %+v, %v", id, told, err)
		}
	}
	if left := kept.workers[2].Unheard; len(left) != 0 {
		t.Errorf("one that never began is told %q beside its task", left)
	}
}

// limited is a chat whose plan is used up while it answers.
type limited struct{ parrot }

func (limited) Converse(_ context.Context, _ string, c lanes.Conversation) error {
	c.Listen()
	c.Heard(lanes.Heard{Session: "s"})
	c.Heard(lanes.Heard{Took: true})
	return lanes.UsedUp("Claude", time.Time{})
}

func TestAChatThatWasCutOffKnowsItWhenItGoesOn(t *testing.T) {
	kept := &shelf{}
	kept.chat.Say("Sail", 0)
	run := usecases.NewRunChatUseCase(kept, &calls{}, &booth{}, &limited{}, noTools{})
	if err := run.Execute(t.Context(), usecases.RunChatInput{Project: harbor}); err != nil {
		t.Fatal(err)
	}
	if !kept.chat.Answering || kept.chat.Trouble.Help != lanes.CarryOn || len(kept.chat.Handed)+len(kept.chat.Unheard) != 0 {
		t.Fatalf("it is %+v", kept.chat)
	}
	p := &parrot{knows: "s"}
	talk(t, kept, p, &booth{})
	if len(p.heard) != 1 || !strings.Contains(p.heard[0], "You were interrupted") || kept.chat.Answering || kept.chat.Trouble.Text != "" {
		t.Errorf("it heard %q, and is %+v", p.heard, kept.chat)
	}
}

func TestLeavingItEndsWhatWaitsToGoOnAndStoppingAllDoesNot(t *testing.T) {
	cut := lanes.Worker{ID: "1", State: lanes.Failed, Trouble: lanes.ErrClosing}
	there := func() *shelf {
		return &shelf{workers: []lanes.Worker{cut}, chat: lanes.Chat{Answering: true, Trouble: lanes.ErrClosing}}
	}
	kept := there()
	if err := usecases.NewStopLanesUseCase(kept, &crew{}, &bells{open: true}, &servers{}).Execute([]lanes.Project{harbor}); err != nil {
		t.Fatal(err)
	}
	if w := kept.workers[0]; !w.CutOff() || kept.chat.Trouble.Help != lanes.CarryOn {
		t.Errorf("after stopping all, the worker is %+v, and the chat %+v", w, kept.chat)
	}
	kept = there()
	if _, err := usecases.NewLeaveCutOffUseCase(kept, &crew{}).Execute(harbor); err != nil {
		t.Fatal(err)
	}
	if w := kept.workers[0]; w.State != lanes.Stopped || kept.chat.Trouble.Text != "" || kept.chat.Answering || len(kept.chat.Unheard) != 1 {
		t.Errorf("after leaving it, the worker is %+v, and the chat %+v", w, kept.chat)
	}
}

func TestOnlyAChatThatIsAtSomethingIsStopped(t *testing.T) {
	for _, busy := range []bool{false, true} {
		kept, calls := &shelf{}, &bells{open: true, busy: busy}
		if err := usecases.NewStopChatUseCase(kept, calls).Execute(harbor); err != nil {
			t.Fatal(err)
		}
		if calls.open || (len(kept.chat.Entries) > 0) != busy {
			t.Errorf("busy %v: it is open %v, and the chat %+v", busy, calls.open, kept.chat)
		}
	}
}

func TestAChatKnowsWhatWasSaidAndNotAnswered(t *testing.T) {
	var chat lanes.Chat
	chat.Say("Sail", 0)
	chat.WorkerEnded(lanes.Worker{ID: "1", State: lanes.Failed, Trouble: lanes.ErrClosing})
	if chat.Lost(); chat.Trouble.Help != lanes.CarryOn {
		t.Errorf("with a worker's end noted since: %+v", chat)
	}
	chat.Halt()
	if chat.Lost(); chat.Trouble.Text != "" {
		t.Errorf("one that the user stopped waits for an answer: %+v", chat)
	}
}

func TestAnInterruptedChatIsNotWokenByAWorker(t *testing.T) {
	r, calls := &room{told: make(chan struct{})}, &bells{}
	kept := &shelf{workers: []lanes.Worker{{ID: "1", State: lanes.Working, ByChat: true}}, chat: lanes.Chat{Trouble: lanes.ErrClosing}}
	if _, err := usecases.NewRunWorkerUseCase(kept, always{}, calls, gitless{}, r, noDesk{}, lanes.Agents{agent{room: r}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if calls.woken != 0 || len(kept.chat.Unheard) != 1 {
		t.Errorf("it was woken %d times, and is told %q", calls.woken, kept.chat.Unheard)
	}
}
