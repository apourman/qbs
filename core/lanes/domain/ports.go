package domain

import (
	"context"
	"io"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Agent is an AI that can be a worker. Its sign-in is between the user, its own command and
// its maker: nothing here reads or passes on any of it.
type Agent interface {
	// Name is what people call it.
	Name() string
	// SignedIn asks its command in sandbox, which runs.
	SignedIn(ctx context.Context, sandbox string) (bool, error)
	// SignIn runs its command for that in sandbox, on the terminal.
	SignIn(ctx context.Context, sandbox string, terminal Terminal) error
	// Work has it do task in sandbox, on the copy of the project there, and tells heard each
	// step. It returns when the agent ends, and a Trouble when that was before the end of its
	// work.
	Work(ctx context.Context, sandbox, task string, heard func(Step)) error
}

// Terminal is the one that the user types on.
type Terminal struct {
	In       io.Reader
	Out, Err io.Writer
}

// Rooms are the sandboxes of workers. Each holds a copy of one project, and is kept for the
// next worker.
type Rooms interface {
	// Open starts the sandbox called name, and makes it if there is none. It fails with a
	// Trouble that says so when sandboxes are not ready.
	Open(ctx context.Context, name string) error
	// Put makes the copy in it what the bundle holds, without what an earlier worker left.
	Put(ctx context.Context, name string, bundle io.Reader) error
	// Take saves what the copy is now, and writes what is new since base to bundle.
	Take(ctx context.Context, name, base string, bundle io.Writer) error
	// Report reads the one that the worker left, and says whether there is one.
	Report(ctx context.Context, name string) (Report, bool, error)
	// Watch tells the space it has every few seconds, until ctx ends.
	Watch(ctx context.Context, name string, tell func(Space))
	// Grow gives it the memory or the disk that is in size and not 0. It fails when this
	// computer has no more.
	Grow(ctx context.Context, name string, size shared.SandboxSize) error
	// Close stops it and keeps what is in it. It starts again with the memory it began with.
	Close(ctx context.Context, name string) error
	// Remove ends it with all that is in it. That there is none is no error.
	Remove(ctx context.Context, name string) error
	// Kept returns the names of those there are, and whether each runs.
	Kept(ctx context.Context) (map[string]bool, error)
}

// Code is a project's code and history on this computer. What a worker made is kept apart from
// it, and none of it runs here: no hook, no filter and no setting.
type Code interface {
	// Newest asks the project's code server for its staging branch. refusal says what the user
	// has to do first, or is "".
	Newest(ctx context.Context, project Project) (start Start, refusal string, err error)
	// Pack writes the history up to commit to bundle.
	Pack(ctx context.Context, project Project, commit string, bundle io.Writer) error
	// Keep keeps what a worker made as one commit on base, and returns that, or "" when it
	// changed nothing.
	Keep(ctx context.Context, project Project, worker, base string, bundle io.Reader) (made string, changes []Change, err error)
	// Difference returns what w changed in the file at path, as Git writes it.
	Difference(ctx context.Context, project Project, w Worker, path string) (string, error)
	// BringIn puts what w made on the project's staging branch, as one commit.
	BringIn(ctx context.Context, project Project, w Worker) (Merged, error)
	// Copy writes the files as w left them to a new folder, without any of Git's own.
	Copy(ctx context.Context, project Project, w Worker) (folder string, err error)
}

// Merged is what came of bringing work in. When Brought is empty, the project is as it was.
type Merged struct {
	Brought Brought
	// Clash names the files that newer work changed too.
	Clash []string
	// Unsaved names the files in the project's folder with changes that are not in its history.
	Unsaved []string
	// Refusal is any other reason, which the user can do something about.
	Refusal string
}

// Lanes keeps what is known of each lane and its workers.
type Lanes interface {
	Lane(project Project) (Lane, error)
	SaveLane(project Project, lane Lane) error
	// Workers returns those of project, the oldest first.
	Workers(project Project) ([]Worker, error)
	// Worker returns the one called id, or an error matching fs.ErrNotExist.
	Worker(project Project, id string) (Worker, error)
	// Add keeps a new one, which gets its ID.
	Add(project Project, worker Worker) (Worker, error)
	// Update changes the worker called id, one change at a time, and returns it. When change
	// returns false, it stays as it was.
	Update(project Project, id string, change func(*Worker) bool) (Worker, error)
	// Projects returns those that have a lane.
	Projects() ([]Project, error)
	// Gone reports whether the folder of the project's code is not there any more.
	Gone(project Project) bool
	// Forget deletes the copies that were made for the user to look at.
	Forget(project Project) error
}

// Shift knows which workers this qbs runs.
type Shift interface {
	// Begin says that the worker called id is at work from now on, in a sandbox of the project
	// that no other worker has.
	Begin(project Project, id string)
	// Work returns that sandbox, and how long the work may go on. The caller calls end when
	// nothing of it runs any more.
	Work(project Project, id string) (ctx context.Context, sandbox string, end func())
	// On reports whether that worker is at work here.
	On(project Project, id string) bool
	// End ends the work of one worker, or of all of project when id is "", or of all there are
	// when project is empty too, and waits until nothing of it runs any more.
	End(project Project, id string)
}
