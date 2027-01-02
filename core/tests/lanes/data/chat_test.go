package data_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// says is a conversation in which the user says text and then nothing more.
func says(ctx context.Context, text string) domain.Conversation {
	said := false
	return domain.Conversation{Brief: domain.ChatBrief, Tools: []domain.Tool{{Name: "look", Input: map[string]any{"type": "object"}}}, Talk: domain.Talk{
		Heard: func(domain.Heard) {},
		Listen: func() (string, bool) {
			if !said {
				said = true
				return text, true
			}
			<-ctx.Done()
			return "", false
		},
	}}
}

func TestAnAgentThatDiesHoldsNobodyUp(t *testing.T) {
	l := newLane(t)
	booths := data.Booths{Rooms: l.rooms}
	if err := booths.Open(t.Context(), l.project); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- l.agent.Converse(ctx, l.project.ChatSandbox(), says(ctx, "!die")) }()
	select {
	case err := <-ended:
		if trouble, ok := errors.AsType[domain.Trouble](err); !ok || !strings.Contains(trouble.Text, "it broke") {
			t.Errorf("it says %v", err)
		}
	case <-time.After(machine.Patience):
		t.Fatal("the chat still waits for an agent that is gone")
	}
}

// prints is a sandbox in which every command prints text and goes on until it is ended.
type prints struct {
	shared.Sandboxes
	text string
}

func (p prints) Run(ctx context.Context, _ string, command shared.SandboxCommand) error {
	if _, err := io.WriteString(command.Out, p.text); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(200 * time.Millisecond):
		return nil
	}
}

func TestAChatWithAnotherToolIsEnded(t *testing.T) {
	for tools, allowed := range map[string]bool{`"WebSearch","mcp__qbs__look"`: true, `"WebSearch","Bash"`: false, `"mcp__other__look"`: false, `"WebFetch"`: false} {
		ctx, cancel := context.WithCancel(t.Context())
		err := data.Claude{Sandboxes: prints{text: `{"type":"system","subtype":"init","tools":[` + tools + "]}\n"}}.Converse(ctx, "chat", says(ctx, "Good morning."))
		cancel()
		if _, ended := errors.AsType[domain.Trouble](err); ended == allowed {
			t.Errorf("with %s: %v", tools, err)
		}
	}
}

// stuck are sandboxes that do not start again once they were stopped.
type stuck struct{ shared.Sandboxes }

func (stuck) Resume(context.Context, string) error { return errors.New("its disk is broken") }

func TestAChatWhoseSandboxIsBrokenGetsANewOne(t *testing.T) {
	l := newLane(t)
	l.rooms.Sandboxes = stuck{l.rooms.Sandboxes}
	booths := data.Booths{Rooms: l.rooms}
	for range 2 {
		if err := errors.Join(booths.Open(t.Context(), l.project), booths.Close(t.Context(), l.project)); err != nil {
			t.Fatal(err)
		}
	}
	if all, err := l.rooms.Kept(t.Context()); err != nil || len(all) != 1 {
		t.Errorf("there are %v, %v", all, err)
	}
}
