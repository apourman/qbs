package usecases_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// hears is an agent that takes so many messages, and is then cut off or ends.
type hears struct {
	agent
	takes  int
	cutOff bool
	told   *[]string
}

func (h hears) Work(ctx context.Context, _ string, talk lanes.Talk) error {
	<-h.room.told // it is watched by now
	talk.Heard(lanes.Heard{Session: "s"})
	for {
		text, more := talk.Listen()
		if !more {
			return ctx.Err()
		}
		*h.told = append(*h.told, text)
		if len(*h.told) > h.takes {
			<-ctx.Done()
			return ctx.Err()
		}
		talk.Heard(lanes.Heard{Took: true})
		talk.Heard(lanes.Heard{Ended: true})
	}
}

func TestAWorkerThatWasCutOffIsToldAgainWhatItNeverTook(t *testing.T) {
	kept := &memory{worker: lanes.Worker{ID: "1", Task: "Build a crane", State: lanes.Working, Unheard: []string{"Make it blue"}}}
	work := func(shift always, takes int) (told []string) {
		r := &room{there: true, told: make(chan struct{})}
		if _, err := usecases.NewRunWorkerUseCase(kept, shift, &bells{}, gitless{}, r, noDesk{}, lanes.Agents{hears{agent: agent{room: r}, takes: takes, told: &told}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
			t.Fatal(err)
		}
		return told
	}
	if told := work(always{stop: true}, 1); len(told) != 2 || kept.worker.State != lanes.Stopped || kept.worker.Session != "s" {
		t.Fatalf("it was told %q, and is %+v", told, kept.worker)
	}
	kept.worker.State = lanes.Working
	if told := work(always{}, 9); len(told) != 1 || !strings.HasPrefix(told[0], "Make it blue") {
		t.Errorf("then it is told %q", told)
	}
	if len(kept.worker.Handed)+len(kept.worker.Unheard) != 0 {
		t.Errorf("something is left: %+v", kept.worker)
	}
}

func TestWhatAWorkerMadeBeforeHoldsWhenMoreCannotBeSaved(t *testing.T) {
	r := &room{lost: errors.New("no more room"), told: make(chan struct{})}
	before := lanes.Report{Summary: "A crane.", Left: []string{"Windows"}}
	kept := &memory{worker: lanes.Worker{ID: "1", State: lanes.Working, Session: "s", From: lanes.Start{Commit: "abc"}, Made: "def", Report: before}}
	if _, err := usecases.NewRunWorkerUseCase(kept, always{}, &bells{}, gitless{}, r, noDesk{}, lanes.Agents{agent{room: r}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if w := kept.worker; w.State != lanes.Failed || w.Made != "def" || w.Report.Summary != "A crane." {
		t.Errorf("it is %+v", w)
	}
}

// shows remembers whether the chat was busy each time.
type shows struct {
	bells
	busy []bool
}

func (s *shows) Show(_ lanes.Project, now lanes.Now) { s.busy = append(s.busy, now.Busy) }

// cutOff is an agent that hears a second message while it answers the first, and dies then.
type cutOff struct{ parrot }

func (c *cutOff) Converse(_ context.Context, _ string, talk lanes.Conversation) error {
	talk.Listen()
	talk.Heard(lanes.Heard{Session: "s"})
	talk.Heard(lanes.Heard{Took: true})
	c.heard = append(c.heard, "first")
	talk.Use(context.Background(), "say", nil)
	talk.Listen()
	talk.Heard(lanes.Heard{Typing: "About the first"})
	talk.Heard(lanes.Heard{Ended: true})
	talk.Heard(lanes.Heard{Typing: "About the sec"})
	return lanes.Trouble{Text: "It broke."}
}

// says has the user say more while the chat is at it.
type says struct {
	noTools
	kept *shelf
}

func (s says) Use(context.Context, lanes.Project, string, []byte) (string, error) {
	s.kept.chat.Say("Second", 0)
	return "", nil
}

func TestAMessageThatAChatNeverTookIsToldAgain(t *testing.T) {
	kept, calls := &shelf{}, &shows{}
	kept.chat.Say("First", 0)
	synctest.Test(t, func(t *testing.T) {
		if err := usecases.NewRunChatUseCase(kept, calls, &booth{}, &cutOff{}, says{kept: kept}).Execute(t.Context(), usecases.RunChatInput{Project: harbor, Rung: make(chan struct{})}); err != nil {
			t.Fatal(err)
		}
	})
	if !slices.Equal(kept.chat.Unheard, []string{"Second"}) || kept.chat.Trouble.Text != "It broke." || kept.chat.Session != "s" {
		t.Errorf("it did not hear %q, and is %+v", kept.chat.Unheard, kept.chat)
	}
	if !calls.busy[len(calls.busy)-1] {
		t.Error("it looks idle while it answers the second message")
	}
}

func TestAnItemWithWorkToCheckGetsNoSecondWorker(t *testing.T) {
	work := ready("1", "Windows")
	work.Brought.Commit = "def"
	kept := &shelf{workers: []lanes.Worker{work}}
	start := func(item string) string {
		started, err := usecases.NewStartWorkerUseCase(kept, &crew{}, lanes.Agents{agent{}}, nil).Execute(usecases.StartWorkerInput{Project: harbor, Item: item})
		if err != nil {
			t.Fatal(err)
		}
		return started.Refusal
	}
	if start("001-crane") == "" {
		t.Error("another worker would hide what is left to check")
	}
	if refusal := start(""); refusal != "" {
		t.Errorf("work without an item: %s", refusal)
	}
}

func TestOnlyTheNewestWorkerOfAnItemGoesOn(t *testing.T) {
	older, newer, other := ready("1", "Windows"), ready("2"), ready("3")
	older.Tried, newer.Tried, other.Item = true, true, "002-rope"
	kept := &shelf{workers: []lanes.Worker{older, newer, other}}
	for id, refused := range map[string]bool{"1": true, "2": false, "3": false} {
		brought, err := usecases.NewBringInWorkUseCase(kept, &crew{}, merges{}, &servers{}).Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: id})
		if err != nil || (brought.Merged.Refusal != "") != refused {
			t.Errorf("bringing in worker %s: %+v, %v", id, brought, err)
		}
	}
	if told, err := usecases.NewTellWorkerUseCase(kept, &crew{}, nil).Execute(usecases.TellWorkerInput{Project: harbor, ID: "1", Message: "Go on"}); err != nil || told.Refusal == "" {
		t.Errorf("telling the older one: %+v, %v", told, err)
	}
}
