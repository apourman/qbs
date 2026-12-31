package usecases

import (
	"cmp"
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
	lanes  lanes.Lanes
	shift  lanes.Shift
	calls  lanes.Calls
	code   lanes.Code
	rooms  lanes.Rooms
	desk   lanes.BacklogDesk
	agents lanes.Agents
}

// NewRunWorkerUseCase returns the use case for workers that are one of agents, whom desk answers.
func NewRunWorkerUseCase(kept lanes.Lanes, shift lanes.Shift, calls lanes.Calls, code lanes.Code, rooms lanes.Rooms, desk lanes.BacklogDesk, agents lanes.Agents) RunWorkerUseCase {
	return RunWorkerUseCase{kept, shift, calls, code, rooms, desk, agents}
}

// saving is how long what a worker made may take to be saved once it ended.
const saving = 10 * time.Minute

const (
	// silence is how long a worker may say and do nothing before its project's chat hears of it. A
	// longer one is told again, each time after twice as long.
	silence = 3 * time.Minute
	// memoryAgain is how often a worker looks whether there is memory for it now.
	memoryAgain = 5 * time.Second
)

// Execute runs the worker once it is its turn. What it made is saved also when it was stopped or
// failed, apart from the project, which stays as it is. The event is nil when there is something
// of it to bring in, or no item that it is for.
func (u RunWorkerUseCase) Execute(in RunWorkerInput) (*lanes.WorkerEnded, error) {
	if u.shift.Full() {
		u.waits(in, "Waiting for another worker to end")
	}
	worker, problem := u.lanes.Worker(in.Project, in.ID)
	turn := u.shift.Work(in.Project, in.ID, worker.Agent) // also without it, since its place has to be given back
	defer turn.End()
	ctx := turn.Ctx
	// It may have been told more while it waited.
	worker, err := u.lanes.Worker(in.Project, in.ID)
	if err = errors.Join(problem, err); err != nil {
		return nil, err
	}
	var full atomic.Bool
	// The sandbox grows also while what was made is saved, after a stop too.
	watching, enough := context.WithCancel(context.WithoutCancel(ctx))
	defer enough()
	var started lanes.Start
	var given lanes.Given
	trouble := turn.Problem
	if ctx.Err() == nil && trouble == nil && worker.Sandbox != "" {
		worker, trouble = u.recover(ctx, in, worker)
	}
	agent, known := u.agents.Named(worker.Agent)
	if trouble == nil && !known {
		trouble = lanes.Trouble{Text: "This qbs cannot run " + worker.Agent + ". Give the work to a new worker."}
	}
	if ctx.Err() == nil && trouble == nil {
		started, given, trouble = u.prepare(ctx, watching, in, agent, worker, turn.Sandbox, &full)
	}
	if started.Commit != "" { // from now on there is something in it to save
		_, _ = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.Sandbox = turn.Sandbox; return true })
	}
	for {
		if started.Commit != "" && trouble == nil {
			trouble = u.work(ctx, in, agent, turn, given.Memory)
		}
		var again bool
		if worker, again, err = u.end(ctx, in, turn.Sandbox, started, trouble, &full); err != nil || !again {
			break
		}
	}
	enough()
	// Its memory is free for others then. The tools that it installed stay for the next.
	if turn.Sandbox != "" {
		_ = u.rooms.Close(context.WithoutCancel(ctx), turn.Sandbox)
	}
	if err != nil {
		return nil, err
	}
	chat, err := u.lanes.Chat(in.Project)
	// A list waits for the end of whoever builds its item, also one that the user gave it to.
	if err == nil && (worker.ByChat || worker.CutOff() || chat.List.Has(worker.Item) >= 0) {
		chat, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.WorkerEnded(worker) })
		// Whoever stopped it knows, and what cut it off keeps the chat from going on too. One that
		// was interrupted waits for the user. It then hears of it with the next message.
		if worker.State != lanes.Stopped && !worker.CutOff() && chat.Trouble.Help != lanes.CarryOn {
			u.calls.Wake(in.Project)
		}
	}
	// One that was cut off or waits for an answer is not over with its item.
	if err != nil || worker.Made != "" || worker.Item == "" || worker.CutOff() || worker.State == lanes.Asking {
		return nil, err
	}
	return &lanes.WorkerEnded{Item: worker.Item}, nil
}

// recover saves what the worker could not before, since the copy that it gets now takes the
// place of the one in its sandbox. It returns the worker as it is then.
func (u RunWorkerUseCase) recover(ctx context.Context, in RunWorkerInput, worker lanes.Worker) (lanes.Worker, error) {
	kept, err := u.rooms.Kept(ctx)
	if err != nil {
		return worker, err
	}
	var report lanes.Report
	var made string
	var changes []lanes.Change
	_, there := kept[worker.Sandbox]
	if there {
		u.waits(in, "Saving what it made before") // its own work has not begun
		err = u.whenRoom(ctx, in, func() (problem error) {
			report, made, changes, problem, _ = rescue(ctx, u.lanes, u.code, u.rooms, in.Project, worker)
			return problem
		})
		if err != nil {
			return worker, lanes.Trouble{Text: "What it made last still stays in its sandbox, not saved: " + err.Error()}
		}
	}
	return u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		if there {
			w.Rescued(report, made, changes)
		}
		w.Sandbox = ""
		return true
	})
}

// whenRoom does what starts a sandbox, as soon as this computer has the memory for it.
func (u RunWorkerUseCase) whenRoom(ctx context.Context, in RunWorkerInput, start func() error) error {
	for waited := false; ; waited = true {
		err := start()
		full, no := errors.AsType[shared.NoRoom](err)
		if !no {
			return err
		}
		if !waited {
			u.waits(in, "Waiting for free memory. "+full.Error())
		}
		select {
		case <-time.After(memoryAgain):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// prepare gets everything ready. started says from where, once there is a copy to save. A worker
// that carries on gets what it made before.
func (u RunWorkerUseCase) prepare(ctx, watching context.Context, in RunWorkerInput, agent lanes.Agent, worker lanes.Worker, sandbox string, full *atomic.Bool) (started lanes.Start, given lanes.Given, err error) {
	if refusal, err := notAllowed(u.lanes, in.Project, agent); err != nil {
		return started, given, err
	} else if refusal != "" {
		return started, given, lanes.Trouble{Text: refusal}
	}
	start, copied := worker.From, cmp.Or(worker.Made, worker.From.Commit)
	if start.Commit == "" {
		u.did(in, "Looking for the newest version of the project")
		var refusal string
		if start, refusal, err = u.code.Newest(ctx, in.Project); err != nil {
			return started, given, err
		}
		if refusal != "" {
			return started, given, lanes.Trouble{Text: refusal}
		}
		copied = start.Commit
		if _, err := u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.From = start; return true }); err != nil {
			return started, given, err
		}
	}
	u.did(in, "Starting its sandbox")
	if err = u.whenRoom(ctx, in, func() (problem error) {
		given, problem = u.rooms.Open(ctx, in.Project, agent.Name(), sandbox)
		return problem
	}); err != nil {
		return started, given, err
	}
	for _, lacks := range given.Lacks {
		u.did(in, lacks)
	}
	if given.Backlog {
		go u.rooms.Answer(ctx, sandbox, u.desk.For(in.Project, worker))
	}
	signedIn, err := agent.SignedIn(ctx, sandbox)
	if err != nil {
		return started, given, err
	}
	if !signedIn {
		return started, given, lanes.Trouble{Text: agent.Name() + " is not signed in yet.", Help: lanes.SignIn}
	}
	go u.rooms.Watch(watching, sandbox, u.growing(watching, sandbox, full))
	u.did(in, "Copying the project into it, from "+start.Branch)
	away, err := put(ctx, u.code, u.rooms, in.Project, start.Commit, copied, sandbox)
	if err != nil {
		return started, given, err
	}
	u.did(in, lanes.LargeAway(away))
	u.did(in, agent.Name()+" is at work")
	return start, given, nil
}

// work lets the agent work until it has done what it was told, messages that came meanwhile
// included.
func (u RunWorkerUseCase) work(ctx context.Context, in RunWorkerInput, agent lanes.Agent, turn lanes.Turn, memory string) error {
	worker, err := u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.TellAgain(); return true })
	if err != nil {
		return err
	}
	ctx, over := context.WithCancel(ctx)
	defer over()
	ended, sound := make(chan struct{}, 1), make(chan struct{}, 1)
	go u.listenFor(ctx, in, sound)
	first := ""
	briefing := worker.Session == "" // until it took its task
	if briefing {
		first = lanes.Briefed(worker.Task)
	}
	session := worker.Session
	listen := func() (string, bool) {
		if first != "" {
			task := first
			first = ""
			return task, true
		}
		for done := false; ; {
			message := ""
			if ctx.Err() == nil {
				_, _ = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { message = w.Next(); return message != "" })
			}
			if message != "" || done || ctx.Err() != nil {
				return message, message != ""
			}
			select {
			case <-turn.Rung:
			case <-ended:
				done = true
			case <-ctx.Done():
			}
		}
	}
	return agent.Work(ctx, turn.Sandbox, lanes.Talk{Session: worker.Session, Model: worker.Model, Memory: memory, Listen: listen, Heard: func(heard lanes.Heard) {
		select {
		case sound <- struct{}{}:
		default:
		}
		if measure := heard.Measure; measure != nil {
			_, _ = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
				w.Running.Learn(measure.Running)
				w.Tokens = w.Tokens.Add(measure.Used)
				return true
			})
			count(u.lanes, in.Project, agent.Name(), *measure)
			return
		}
		session = cmp.Or(heard.Session, session)
		if heard.Took || heard.Step.Text != "" {
			_, _ = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
				if heard.Took {
					w.Session = session // it has the task in it now
					if !briefing {
						w.Took()
					}
					briefing = false
				}
				w.Did(heard.Step)
				return true
			})
		}
		if heard.Ended {
			select {
			case ended <- struct{}{}:
			default:
			}
		}
	}})
}

// listenFor tells the chat when there was no sound of the worker for a while, until ctx ends.
func (u RunWorkerUseCase) listenFor(ctx context.Context, in RunWorkerInput, sound <-chan struct{}) {
	last, next := time.Now(), silence
	for {
		select {
		case <-ctx.Done():
			return
		case <-sound:
			last, next = time.Now(), silence
		case <-time.After(next):
			next *= 2
			// It has to do with it from now on, and hears how it ends.
			worker, err := u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool { w.ByChat = true; return true })
			var chat lanes.Chat
			if err == nil {
				chat, err = u.lanes.UpdateChat(in.Project, func(c *lanes.Chat) { c.WorkerSilent(worker, time.Since(last)) })
			}
			if err == nil && chat.Trouble.Help != lanes.CarryOn {
				u.calls.Wake(in.Project)
			}
		}
	}
}

// end saves what the worker made and ends it, or says that it has to go on, since it was told
// something that it did not hear.
func (u RunWorkerUseCase) end(ctx context.Context, in RunWorkerInput, sandbox string, started lanes.Start, trouble error, full *atomic.Bool) (worker lanes.Worker, again bool, err error) {
	stopped := ctx.Err() != nil
	closing := errors.Is(context.Cause(ctx), lanes.ErrClosing)
	if stopped {
		trouble = nil // it ended because the user said so
	}
	report, made, changes, saved := lanes.NoReport(), "", []lanes.Change(nil), false
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), saving)
	defer cancel()
	if started.Commit != "" {
		u.did(in, "Saving what it made")
		var problem error
		if report, made, changes, problem = take(after, u.lanes, u.code, u.rooms, in, sandbox, started.Commit); problem != nil {
			trouble = errors.Join(trouble, problem)
		}
		saved = problem == nil
	}
	worker, err = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		if again = len(w.Unheard) > 0 && !stopped && trouble == nil; again {
			return false
		}
		if !saved && w.Made != "" {
			w.State = lanes.Finished // what it made before still holds
		} else {
			w.Finish(report, made, changes, full.Load())
		}
		if !stopped && trouble == nil {
			w.Handed = nil
		}
		w.Ended, w.Waiting = time.Now(), false
		switch {
		case saved:
			w.Sandbox = ""
		case started.Commit != "": // what is in there is not saved, and stays
			w.Sandbox = sandbox
			w.Did(lanes.NotSaved(trouble))
		}
		if stopped {
			w.State = lanes.Stopped
		}
		if closing {
			w.State, w.Trouble = lanes.Failed, lanes.ErrClosing
		}
		if trouble != nil && !closing { // one that qbs closed under is interrupted, whatever else
			w.State = lanes.Failed
			if known, ok := errors.AsType[lanes.Trouble](trouble); ok {
				w.Trouble = known
			} else {
				w.Trouble = lanes.Trouble{Text: trouble.Error()}
			}
			if full.Load() {
				w.Trouble.Text = "The disk of its sandbox was full. " + w.Trouble.Text
			}
		}
		return true
	})
	return worker, again, err
}

// growing gives a sandbox more before something in it fails.
func (u RunWorkerUseCase) growing(ctx context.Context, sandbox string, full *atomic.Bool) func(lanes.Space) {
	return func(space lanes.Space) {
		if space.Full() {
			full.Store(true)
		}
		// Each by itself, since there may be room for one of them only. One that this computer
		// refuses is asked for again a few seconds later.
		if disk := space.WantsDisk(); disk != 0 {
			_ = u.rooms.Grow(ctx, sandbox, shared.SandboxSize{Disk: disk})
		}
		if memory := space.WantsMemory(); memory != 0 {
			_ = u.rooms.Grow(ctx, sandbox, shared.SandboxSize{Memory: memory})
		}
	}
}

// take saves the work and reads the report. What the worker learned about the project holds
// for the ones after it.
func take(ctx context.Context, kept lanes.Lanes, code lanes.Code, rooms lanes.Rooms, in RunWorkerInput, sandbox, base string) (report lanes.Report, made string, changes []lanes.Change, err error) {
	report, there, err := rooms.Report(ctx, sandbox)
	if err == nil && there {
		var lane lanes.Lane
		if lane, err = kept.Lane(in.Project); err == nil {
			lane.Learn(report)
			err = kept.SaveLane(in.Project, lane)
		}
	}
	if !there {
		report = lanes.NoReport()
	}
	problem := through(
		func(bundle io.Writer) error { return rooms.Take(ctx, sandbox, base, bundle) },
		func(bundle io.Reader) (err error) {
			made, changes, err = code.Keep(ctx, in.Project, in.ID, base, bundle)
			return err
		},
	)
	if problem == nil && made != "" {
		problem = takeLarge(ctx, code, rooms, in.Project, sandbox, base, made)
	}
	if problem != nil {
		made, changes = "", nil // without its large files it is not all there
	}
	return report, made, changes, errors.Join(err, problem)
}

// takeLarge saves the large files that made points at and base does not.
func takeLarge(ctx context.Context, code lanes.Code, rooms lanes.Rooms, project lanes.Project, sandbox, base, made string) error {
	wanted, err := code.NewLarge(ctx, project, base, made)
	if err != nil || len(wanted) == 0 {
		return err
	}
	return through(
		func(archive io.Writer) error { return rooms.TakeLarge(ctx, sandbox, wanted, archive) },
		func(archive io.Reader) error { return code.KeepLarge(ctx, project, wanted, archive) },
	)
}

// put makes the copy in sandbox what project was at commit, which is start or what a worker made of it,
// and returns how many of its large files are not on this computer. The copy has a pointer in the place
// of each.
func put(ctx context.Context, code lanes.Code, rooms lanes.Rooms, project lanes.Project, start, commit, sandbox string) (away int, err error) {
	if err := through(
		func(bundle io.Writer) error { return code.Pack(ctx, project, commit, bundle) },
		func(bundle io.Reader) error { return rooms.Put(ctx, sandbox, bundle) },
	); err != nil {
		return 0, err
	}
	here, missing, err := code.Large(ctx, project, start, commit)
	if err != nil || len(here)+len(missing) == 0 {
		return 0, err
	}
	return len(missing), through(
		func(archive io.Writer) error { return code.PackLarge(ctx, project, here, archive) },
		func(archive io.Reader) error { return rooms.PutLarge(ctx, sandbox, archive) },
	)
}

func (u RunWorkerUseCase) did(in RunWorkerInput, what string) {
	_, _ = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		now := time.Now()
		if w.Waiting {
			w.Waiting, w.Started = false, now // it is timed from here
		}
		w.Did(lanes.Step{At: now, Text: what})
		return true
	})
}

// waits says why the worker does not begin yet.
func (u RunWorkerUseCase) waits(in RunWorkerInput, why string) {
	_, _ = u.lanes.Update(in.Project, in.ID, func(w *lanes.Worker) bool {
		w.Waiting = true
		w.Did(lanes.Step{At: time.Now(), Text: why})
		return true
	})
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
