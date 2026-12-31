package usecases

import (
	"cmp"
	"context"
	"strings"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// TryWorkInput is a command to check something with.
type TryWorkInput struct {
	Project lanes.Project
	// ID names the worker whose work it is run on, or is "" for the project as it is.
	ID string
	// Command is for sh, and Why says to the user what it checks.
	Command, Why string
}

// TriedWork is how that went.
type TriedWork struct {
	Said    string
	Code    int
	Refusal string
}

// TryWorkUseCase runs a command on a copy of what a worker made or of the project, for the
// project's chat. It does so in a sandbox of the workers, never in that of the chat, whose
// conversation it could change there.
type TryWorkUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	code  lanes.Code
	rooms lanes.Rooms
	// agent is the usual one.
	agent string
}

// NewTryWorkUseCase returns the use case over rooms, where agent is the name of the usual one.
func NewTryWorkUseCase(kept lanes.Lanes, shift lanes.Shift, code lanes.Code, rooms lanes.Rooms, agent string) TryWorkUseCase {
	return TryWorkUseCase{kept, shift, code, rooms, agent}
}

// trying is how long one command may take.
const trying = 3 * time.Minute

// Execute keeps nothing of what the command changes in the copy, unless the worker is still at
// work: then it runs beside it, on the same one. The notes in the sandbox are the project's own, as
// for a worker.
func (u TryWorkUseCase) Execute(ctx context.Context, in TryWorkInput) (TriedWork, error) {
	if _, err := u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.Note("Checked: " + in.Why) }); err != nil {
		return TriedWork{}, err
	}
	if in.ID == "" {
		start, refusal, err := u.code.Newest(ctx, in.Project)
		if err != nil || refusal != "" {
			return TriedWork{Refusal: refusal}, err
		}
		return u.on(ctx, in, "", start.Commit, start.Commit)
	}
	if sandbox := u.shift.Sandbox(in.Project, in.ID); sandbox != "" {
		return u.run(ctx, sandbox, in.Command)
	}
	worker, err := u.lanes.Worker(in.Project, in.ID)
	if err != nil {
		return TriedWork{}, err
	}
	commit := cmp.Or(worker.Made, worker.From.Commit)
	if commit == "" {
		return TriedWork{Refusal: "This worker never got a copy of the project."}, nil
	}
	start := worker.From.Commit
	if worker.Brought.Commit != "" {
		start = commit // what it made is the project's own by now
	}
	tried, err := u.on(ctx, in, worker.Agent, start, commit)
	if err == nil && tried.Refusal == "" && tried.Code == 0 {
		_, err = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
			same := w.State != lanes.Working && w.Made == worker.Made
			w.Tried = w.Tried || same
			return same
		})
	}
	return tried, err
}

// on runs the command on a copy of commit, which a worker made of start or which is start, in a sandbox of agent, or of the usual one for "". It has
// the tools that its workers installed.
func (u TryWorkUseCase) on(ctx context.Context, in TryWorkInput, agent, start, commit string) (TriedWork, error) {
	agent = cmp.Or(agent, u.agent)
	turn := u.shift.Visit(ctx, in.Project, agent)
	defer turn.End()
	if turn.Problem != nil {
		return TriedWork{}, turn.Problem
	}
	if _, err := u.rooms.Open(turn.Ctx, in.Project, agent, turn.Sandbox); err != nil {
		return TriedWork{}, err
	}
	defer func() { _ = u.rooms.Close(context.WithoutCancel(ctx), turn.Sandbox) }()
	away, err := put(turn.Ctx, u.code, u.rooms, in.Project, start, commit, turn.Sandbox)
	if err != nil {
		return TriedWork{}, err
	}
	tried, err := u.run(turn.Ctx, turn.Sandbox, in.Command)
	tried.Said = strings.TrimSpace(tried.Said + "\n" + lanes.LargeAway(away))
	return tried, err
}

func (u TryWorkUseCase) run(ctx context.Context, sandbox, command string) (TriedWork, error) {
	limited, cancel := context.WithTimeout(ctx, trying)
	defer cancel()
	said, code, err := u.rooms.Try(limited, sandbox, command)
	if limited.Err() != nil && ctx.Err() == nil {
		return TriedWork{Said: said, Refusal: "It took longer than " + trying.String() + " and was ended."}, nil
	}
	return TriedWork{Said: said, Code: code}, err
}
