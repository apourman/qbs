package usecases

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// RunChatInput opens a chat.
type RunChatInput struct {
	Project lanes.Project
	// Rung says that there is something that the chat did not hear yet.
	Rung <-chan struct{}
}

// RunChatUseCase keeps the chat of a project open, for as long as there is something to say.
type RunChatUseCase struct {
	lanes  lanes.Lanes
	calls  lanes.Calls
	booths lanes.Booths
	talker lanes.Talker
	tools  lanes.Toolbox
}

// NewRunChatUseCase returns the use case for chats that are talker and can use tools.
func NewRunChatUseCase(kept lanes.Lanes, calls lanes.Calls, booths lanes.Booths, talker lanes.Talker, tools lanes.Toolbox) RunChatUseCase {
	return RunChatUseCase{kept, calls, booths, talker, tools}
}

// quiet is how long a chat stays open when nobody says anything. The next message then takes a
// few seconds longer, and until then its sandbox takes no memory.
const quiet = 10 * time.Minute

// Execute returns when the chat was quiet for a while, when ctx ends, or when it cannot go on,
// which the chat then says. What it did not hear waits for the next time.
func (u RunChatUseCase) Execute(ctx context.Context, in RunChatInput) error {
	_, err := u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.Trouble = lanes.Trouble{} })
	if err != nil {
		return err
	}
	err = u.open(ctx, in)
	defer func() { _ = u.booths.Close(context.WithoutCancel(ctx), in.Project) }()
	if err != nil || ctx.Err() != nil {
		return u.wrong(ctx, in, err)
	}
	for {
		again, err := u.converse(ctx, in)
		if err != nil || !again {
			return u.wrong(ctx, in, err)
		}
	}
}

// open gets the sandbox and the sign-in ready.
func (u RunChatUseCase) open(ctx context.Context, in RunChatInput) error {
	if err := u.booths.Open(ctx, in.Project); err != nil {
		return err
	}
	signedIn, err := u.talker.SignedIn(ctx, in.Project.ChatSandbox())
	if err == nil && !signedIn {
		err = lanes.Trouble{Text: u.talker.Name() + " is not signed in yet.", Help: lanes.SignIn}
	}
	return err
}

// wrong keeps why the chat does not go on, for the user.
func (u RunChatUseCase) wrong(ctx context.Context, in RunChatInput, why error) error {
	if why == nil || ctx.Err() != nil {
		return nil
	}
	trouble, known := errors.AsType[lanes.Trouble](why)
	if !known {
		trouble = lanes.Trouble{Text: why.Error()}
	}
	_, err := u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.Trouble = trouble })
	return err
}

// converse has the agent talk. again says that it could not carry on the earlier conversation,
// so a new one is to begin.
func (u RunChatUseCase) converse(ctx context.Context, in RunChatInput) (again bool, err error) {
	chat, err := u.lanes.Chat(in.Project)
	if err != nil {
		return false, err
	}
	talking, over := context.WithCancel(ctx)
	defer over()
	var turn sync.Mutex // of what both sides of the conversation change
	// waiting is what the agent was told and did not take yet.
	now, waiting, session := lanes.Now{Open: true}, []string(nil), chat.Session
	show := func(change func()) {
		turn.Lock()
		defer turn.Unlock()
		change()
		u.calls.Show(in.Project, now)
	}
	listen := func() (string, bool) {
		for {
			text, broken := "", false
			show(func() {
				if talking.Err() != nil {
					return
				}
				if _, err := u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { text = c.Hear() }); err != nil {
					broken = true
				} else if text != "" {
					now.Busy, waiting = true, append(waiting, text)
				}
			})
			if text != "" || broken {
				return text, !broken
			}
			select {
			case <-in.Rung:
			case <-talking.Done():
				return "", false
			case <-time.After(quiet):
				busy := false
				show(func() { busy = now.Busy })
				if !busy {
					return "", false
				}
			}
		}
	}
	heard := func(what lanes.Heard) {
		if what.Measure != nil {
			u.measured(in, *what.Measure)
			return
		}
		session = cmp.Or(what.Session, session)
		if what.Took {
			what.Session = session // the conversation is worth carrying on now
		} else {
			what.Session = ""
		}
		u.keep(in, what)
		show(func() {
			switch {
			case what.Typing != "":
				now.Typing += what.Typing
			case what.Step.Said:
				now.Typing = ""
			}
			if what.Took && len(waiting) > 0 {
				waiting = waiting[1:]
			}
			now.Busy = !what.Ended
			if what.Ended {
				now.Typing = ""
			}
		})
	}
	err = u.talker.Converse(talking, in.Project.ChatSandbox(), lanes.Conversation{
		Brief: lanes.ChatBrief, Tools: u.tools.Tools(),
		Use: func(ctx context.Context, name string, input []byte) (string, error) {
			return u.tools.Use(ctx, in.Project, name, input)
		},
		Talk: lanes.Talk{
			Session: chat.Session, Model: chat.Chosen.Model, Effort: chat.Chosen.Effort, Listen: listen, Heard: heard,
			Chosen: func() lanes.Choice {
				chat, _ := u.lanes.Chat(in.Project) // which keeps the earlier choice when it cannot be read
				return chat.Chosen
			},
		},
	})
	over()
	turn.Lock()
	defer turn.Unlock()
	lost := errors.Is(err, lanes.ErrForgotten)
	if len(waiting) == 0 && !lost {
		return false, err
	}
	// It ended before it took that, so it is told again.
	_, problem := u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		c.Unheard = append(waiting, c.Unheard...)
		if lost {
			c.Session = ""
			c.Note("The earlier conversation could not be picked up. The chat knows only what is said from here on.")
		}
	})
	if lost {
		return ctx.Err() == nil, problem
	}
	return false, errors.Join(err, problem)
}

// measured keeps what the agent's command said about the chat.
func (u RunChatUseCase) measured(in RunChatInput, measure lanes.Measure) {
	chat, err := u.lanes.Chat(in.Project)
	if running := chat.Running; err == nil {
		if running.Learn(measure.Running); running != chat.Running {
			_, _ = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.Running.Learn(measure.Running) })
		}
	}
	count(u.lanes, in.Project, u.talker.Name(), measure)
}

// count keeps what a measure says of the project's use, and of the user's account with agent.
// A number that cannot be written is left out of the page, and stops no work.
func count(kept lanes.Lanes, project lanes.Project, agent string, measure lanes.Measure) {
	if len(measure.Used) > 0 {
		_ = kept.Count(project, func(c *lanes.Counts) { c.Add(time.Now(), measure.Used) })
	}
	if measure.Plan == nil && len(measure.Offers) == 0 {
		return
	}
	_ = kept.UpdateAccount(agent, func(a *lanes.Account) {
		if measure.Plan != nil {
			a.Plan = *measure.Plan
		}
		if len(measure.Offers) > 0 {
			a.Offers = measure.Offers
		}
	})
}

// keep adds what the agent did to the conversation.
func (u RunChatUseCase) keep(in RunChatInput, what lanes.Heard) {
	if what.Session == "" && what.Step.Text == "" && what.Wrong == "" {
		return
	}
	_, _ = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) {
		switch {
		case what.Session != "":
			c.Session = what.Session
		case what.Step.Said:
			c.Answer(what.Step.Text)
		case what.Step.Text != "":
			c.Note(what.Step.Text)
		case what.Wrong != "":
			c.Stopped(what.Wrong)
		}
	})
}
