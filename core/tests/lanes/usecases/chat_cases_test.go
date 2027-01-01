package usecases_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

// booth is the sandbox of a chat.
type booth struct {
	lacks error
	open  bool
}

func (b *booth) Open(context.Context, lanes.Project) error  { b.open = b.lacks == nil; return b.lacks }
func (b *booth) Close(context.Context, lanes.Project) error { b.open = false; return nil }

// parrot says again whatever it is told.
type parrot struct {
	signedOut bool
	// knows is the conversation that it still has.
	knows string
	// dies has it end before it says anything.
	dies  bool
	heard []string
}

func (*parrot) Name() string                                     { return "Claude" }
func (p *parrot) SignedIn(context.Context, string) (bool, error) { return !p.signedOut, nil }
func (p *parrot) Converse(_ context.Context, _ string, c lanes.Conversation) error {
	if c.Session != "" && c.Session != p.knows {
		return lanes.ErrForgotten
	}
	c.Heard(lanes.Heard{Session: "new"})
	for {
		text, more := c.Listen()
		if !more {
			return nil
		}
		if p.dies {
			return lanes.Trouble{Text: "It broke."}
		}
		c.Heard(lanes.Heard{Took: true})
		p.heard = append(p.heard, text)
		c.Heard(lanes.Heard{Step: lanes.Step{Said: true, Text: text}})
		c.Heard(lanes.Heard{Ended: true})
	}
}

type noTools struct{ lanes.Toolbox }

func (noTools) Tools(lanes.Project) []lanes.Tool { return nil }

type calls struct{ bells }

func (*calls) Show(lanes.Project, lanes.Now) {}

// talk opens the chat, with what it has not heard, until it is quiet.
func talk(t *testing.T, kept *shelf, p *parrot, b *booth) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		run := usecases.NewRunChatUseCase(kept, &calls{}, b, p, noTools{})
		began := time.Now()
		if err := run.Execute(t.Context(), usecases.RunChatInput{Project: harbor, Rung: make(chan struct{})}); err != nil {
			t.Fatal(err)
		}
		if b.open || time.Since(began) > time.Hour {
			t.Errorf("open after %s: %v", time.Since(began), b.open)
		}
	})
}

func TestAChatThatCannotGoOnKeepsWhatItWasTold(t *testing.T) {
	for name, c := range map[string]struct {
		talker  parrot
		booth   booth
		trouble lanes.Trouble
	}{
		"nobody is signed in": {talker: parrot{signedOut: true}, trouble: lanes.Trouble{Text: "Claude is not signed in yet.", Help: lanes.SignIn}},
		"no sandboxes":        {booth: booth{lacks: lanes.Trouble{Text: "Not ready.", Help: lanes.SetUp}}, trouble: lanes.Trouble{Text: "Not ready.", Help: lanes.SetUp}},
		"it breaks":           {talker: parrot{dies: true}, trouble: lanes.Trouble{Text: "It broke."}},
	} {
		kept := &shelf{}
		kept.chat.Say("Sail", 0)
		talk(t, kept, &c.talker, &c.booth)
		if kept.chat.Trouble != c.trouble || len(kept.chat.Unheard) != 1 {
			t.Errorf("%s: %+v, and it did not hear %q", name, kept.chat.Trouble, kept.chat.Unheard)
		}
		well := &parrot{knows: kept.chat.Session}
		talk(t, kept, well, &booth{})
		if kept.chat.Trouble != (lanes.Trouble{}) || len(well.heard) != 1 || well.heard[0] != "Sail" {
			t.Errorf("%s, then well: %+v, and it heard %q", name, kept.chat.Trouble, well.heard)
		}
	}
}

func TestAConversationThatIsGoneBeginsAnew(t *testing.T) {
	kept := &shelf{chat: lanes.Chat{Session: "old"}}
	kept.chat.Say("Sail", 0)
	p := &parrot{knows: "another"}
	talk(t, kept, p, &booth{})
	if len(p.heard) != 1 || kept.chat.Session != "new" || kept.chat.Trouble.Text != "" {
		t.Errorf("it heard %q, and is %+v", p.heard, kept.chat)
	}
	if !strings.Contains(kept.chat.Entries[1].Text, "could not be picked up") {
		t.Errorf("the user is told %+v", kept.chat.Entries)
	}
}

func TestAMessageForAWorkerIsHeardWheneverItComes(t *testing.T) {
	at := lanes.Worker{ID: "1", Title: "Crane", State: lanes.Working, From: lanes.Start{Commit: "abc"}}
	kept, shift := &shelf{workers: []lanes.Worker{at}}, &crew{on: []string{"1"}}
	tell := func() usecases.ToldWorker {
		told, err := usecases.NewTellWorkerUseCase(kept, shift, nil).Execute(usecases.TellWorkerInput{Project: harbor, ID: "1", Message: "Blue"})
		if err != nil {
			t.Fatal(err)
		}
		return told
	}
	if told := tell(); told.Again || len(shift.rung) != 1 || len(kept.workers[0].Unheard) != 1 {
		t.Errorf("at work: %+v, and it was rung %q", told, shift.rung)
	}
	shift.on, kept.workers[0].State = nil, lanes.Finished
	if told := tell(); !told.Again || !shift.On(harbor, "1") || kept.workers[0].State != lanes.Working {
		t.Errorf("ended: %+v", told)
	}
	shift.on, kept.lane.Missing, kept.workers[0].State = nil, "Windows", lanes.Finished
	if told := tell(); told.Refusal == "" || shift.On(harbor, "1") {
		t.Errorf("in a project that cannot be built: %+v", told)
	}
}

func TestOnlyTheUserBringsInWhatStartsProgramsByItself(t *testing.T) {
	work := ready("1")
	work.ByChat, work.Tried, work.Changes = true, true, []lanes.Change{{Path: ".vscode/tasks.json", Kind: lanes.Added}}
	kept := &shelf{workers: []lanes.Worker{work}}
	bring := usecases.NewBringInWorkUseCase(kept, &crew{}, merges{}, &servers{})
	got, err := bring.Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: "1", ByChat: true})
	if err != nil || !strings.Contains(got.Merged.Refusal, `".vscode/tasks.json"`) || !strings.Contains(got.Merged.Refusal, "Only the user") || kept.workers[0].Brought.Commit != "" {
		t.Errorf("the chat: %+v, %v", got.Merged, err)
	}
	got, err = bring.Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: "1"})
	if err != nil || got.Merged.Refusal != "" || kept.workers[0].Brought.Commit == "" {
		t.Errorf("the user: %+v, %v", got.Merged, err)
	}
}

func TestWhatIsLeftOfTheChatsWorkIsInTheChat(t *testing.T) {
	work := ready("1", "Windows")
	work.ByChat, work.Tried = true, true
	kept := &shelf{workers: []lanes.Worker{work}}
	brought, err := usecases.NewBringInWorkUseCase(kept, &crew{}, merges{}, &servers{}).Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: "1", ByChat: true})
	if err != nil || len(brought.Left) != 1 || brought.Done != nil {
		t.Fatalf("%+v, %v", brought, err)
	}
	last := kept.chat.Entries[len(kept.chat.Entries)-1]
	if last.Kind != lanes.ToCheck || last.Worker != "1" || last.List[0] != "Windows" {
		t.Errorf("the chat shows %+v", last)
	}
	if done, err := usecases.NewConfirmCheckUseCase(kept).Execute(usecases.ConfirmCheckInput{Project: harbor, ID: "1"}); err != nil || done == nil {
		t.Errorf("checked: %+v, %v", done, err)
	}
	if heard := kept.chat.Hear(); !strings.Contains(heard, "The user checked") {
		t.Errorf("the chat hears %q", heard)
	}
}
