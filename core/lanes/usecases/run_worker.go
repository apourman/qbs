package usecases

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// RunWorkerInput names a worker that StartWorkerUseCase asked for.
type RunWorkerInput struct {
	Project lanes.Project
	ID      string
}

// RunWorkerUseCase has a worker do its work, which takes as long as that does.
type RunWorkerUseCase struct {
	lanes lanes.Lanes
	shift lanes.Shift
	code  lanes.Code
	rooms lanes.Rooms
	agent lanes.Agent
}

// NewRunWorkerUseCase returns the use case for workers that are agent.
func NewRunWorkerUseCase(kept lanes.Lanes, shift lanes.Shift, code lanes.Code, rooms lanes.Rooms, agent lanes.Agent) RunWorkerUseCase {
	return RunWorkerUseCase{kept, shift, code, rooms, agent}
}

// saving is how long what a worker made may take to be saved once it ended.
const saving = 10 * time.Minute

// Execute runs the worker. What it made is saved also when it was stopped or failed, apart
// from the project, which stays as it is. The event is nil when there is something of it to
// bring in.
func (u RunWorkerUseCase) Execute(in RunWorkerInput) (*lanes.WorkerEnded, error) {
	ctx, sandbox, end := u.shift.Work(in.Project, in.ID)
	defer end()
	worker, err := u.lanes.Update(in.Project, in.ID, func(*lanes.Worker) bool { return false })
	if err != nil {
		return nil, err
	}
	var full atomic.Bool
	started, trouble := u.work(ctx, in, worker, sandbox, &full)
	stopped := ctx.Err() != nil
	report, made, changes := lanes.NoReport(), "", []lanes.Change(nil)
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), saving)
	defer cancel()
	if started.Commit != "" {
		u.did(in, "Saving what it made")
		var problem error
		if report, made, changes, problem = u.take(after, in, sandbox, started.Commit); problem != nil {
			trouble = errors.Join(trouble, problem)
		}
	}
	// Its memory is free for others then. The tools that it installed stay for the next.
	_ = u.rooms.Close(after, sandbox)
	worker, err = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		w.Finish(report, made, changes, full.Load())
		w.Ended = time.Now()
		switch {
		case stopped:
			w.State = lanes.Stopped
		case trouble != nil:
			w.State = lanes.Failed
			if known, ok := errors.AsType[lanes.Trouble](trouble); ok {
				w.Trouble = known
			} else {
				w.Trouble = lanes.Trouble{Text: trouble.Error()}
			}
			if full.Load() {
				w.Trouble = lanes.Trouble{Text: "The disk of its sandbox was full. " + w.Trouble.Text}
			}
		}
		return true
	})
	if err != nil || made != "" {
		return nil, err
	}
	return &lanes.WorkerEnded{Item: worker.Item}, nil
}

// work gets everything ready and lets the agent work. started says from where, once there is a
// copy to save.
func (u RunWorkerUseCase) work(ctx context.Context, in RunWorkerInput, worker lanes.Worker, sandbox string, full *atomic.Bool) (started lanes.Start, err error) {
	u.did(in, "Looking for the newest version of the project")
	start, refusal, err := u.code.Newest(ctx, in.Project)
	if err != nil {
		return started, err
	}
	if refusal != "" {
		return started, lanes.Trouble{Text: refusal}
	}
	if _, err := u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.From = start; return true }); err != nil {
		return started, err
	}
	u.did(in, "Starting its sandbox")
	if err := u.rooms.Open(ctx, sandbox); err != nil {
		return started, err
	}
	signedIn, err := u.agent.SignedIn(ctx, sandbox)
	if err != nil {
		return started, err
	}
	if !signedIn {
		return started, lanes.Trouble{Text: u.agent.Name() + " is not signed in yet.", Help: lanes.SignIn}
	}
	u.did(in, "Copying the project into it, from "+start.Branch)
	if err := through(
		func(bundle io.Writer) error { return u.code.Pack(ctx, in.Project, start.Commit, bundle) },
		func(bundle io.Reader) error { return u.rooms.Put(ctx, sandbox, bundle) },
	); err != nil {
		return started, err
	}
	watching, enough := context.WithCancel(ctx)
	defer enough()
	go u.rooms.Watch(watching, sandbox, u.growing(watching, sandbox, full))
	u.did(in, u.agent.Name()+" is at work")
	return start, u.agent.Work(ctx, sandbox, lanes.Briefed(worker.Task), func(step lanes.Step) {
		_, _ = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.Did(step); return true })
	})
}

// growing gives a sandbox more before something in it fails.
func (u RunWorkerUseCase) growing(ctx context.Context, sandbox string, full *atomic.Bool) func(lanes.Space) {
	var refused shared.SandboxSize // asked for in vain
	grow := func(size shared.SandboxSize) bool {
		if size == refused {
			return false
		}
		if u.rooms.Grow(ctx, sandbox, size) != nil {
			refused = size
			return false
		}
		return true
	}
	return func(space lanes.Space) {
		if space.Full() {
			full.Store(true)
		}
		size := space.Has()
		if disk := space.WantsDisk(); disk != 0 && grow(shared.SandboxSize{Memory: size.Memory, Disk: disk}) {
			size.Disk = disk
		}
		if memory := space.WantsMemory(); memory != 0 {
			grow(shared.SandboxSize{Memory: memory, Disk: size.Disk})
		}
	}
}

// take saves the work and reads the report. What the worker learned about the project holds
// for the ones after it.
func (u RunWorkerUseCase) take(ctx context.Context, in RunWorkerInput, sandbox, base string) (report lanes.Report, made string, changes []lanes.Change, err error) {
	report, there, err := u.rooms.Report(ctx, sandbox)
	if err == nil && there {
		var lane lanes.Lane
		if lane, err = u.lanes.Lane(in.Project); err == nil {
			lane.Learn(report)
			err = u.lanes.SaveLane(in.Project, lane)
		}
	}
	if !there {
		report = lanes.NoReport()
	}
	return report, made, changes, errors.Join(err, through(
		func(bundle io.Writer) error { return u.rooms.Take(ctx, sandbox, base, bundle) },
		func(bundle io.Reader) (err error) {
			made, changes, err = u.code.Keep(ctx, in.Project, in.ID, base, bundle)
			return err
		},
	))
}

func (u RunWorkerUseCase) did(in RunWorkerInput, what string) {
	_, _ = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.Did(lanes.Step{At: time.Now(), Text: what}); return true })
}

// through hands what from writes to to, and returns the error of the one that failed first.
func through(from func(io.Writer) error, to func(io.Reader) error) error {
	reader, writer := io.Pipe()
	ended := make(chan error, 1)
	go func() {
		err := from(writer)
		writer.CloseWithError(err)
		ended <- err
	}()
	err := to(reader)
	reader.CloseWithError(errors.Join(err, io.ErrClosedPipe))
	if wrote := <-ended; wrote != nil && !errors.Is(wrote, io.ErrClosedPipe) {
		return wrote
	}
	return err
}
