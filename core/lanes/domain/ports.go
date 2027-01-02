package domain

import (
	"context"
	"io"
	"slices"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Agent is an AI that can be a worker.
type Agent interface {
	// Name is what people call it.
	Name() string
	// SignedIn asks its command in sandbox, which runs, whether it can work.
	SignedIn(ctx context.Context, sandbox string) (bool, error)
	// Models are those it can use, the cheapest first.
	Models() []Model
	// Work has it do what it is told in sandbox, on the copy of the project there. It returns
	// when Listen says that there is no more and the agent has ended, and a Trouble when that
	// was before the end of its work.
	Work(ctx context.Context, sandbox string, talk Talk) error
}

// SignInAgent is one that somebody has to sign in to. Its sign-in is between the user, its own command
// and its maker: nothing here reads or passes on any of it.
type SignInAgent interface {
	Agent
	// SignIn runs its command for that in sandbox, on the terminal.
	SignIn(ctx context.Context, sandbox string, terminal Terminal) error
	// SignInByLink runs it in a sandbox of Rooms.OpenToSignIn, for somebody with a browser on this
	// computer. show gets the address of its maker's page, which says nothing secret. The browser
	// brings the answer from there to the command itself, so nothing of it comes this way.
	SignInByLink(ctx context.Context, sandbox string, show func(link string)) error
}

// ConsoleAgent is what a SignInAgent is too when an account of its maker's Console, which is paid
// for by what is used, can sign in to it. Only its own prompt on a terminal keeps that sign-in where sandboxes find it.
type ConsoleAgent interface {
	// SignInToConsole runs that prompt in sandbox, on the terminal.
	SignInToConsole(ctx context.Context, sandbox string, terminal Terminal) error
}

// Agents are all that can be a worker. The first one is the usual one.
type Agents []Agent

// Named returns the agent that people call name, or the usual one for "".
func (a Agents) Named(name string) (Agent, bool) {
	i := slices.IndexFunc(a, func(agent Agent) bool { return name == "" || agent.Name() == name })
	if i < 0 {
		return nil, false
	}
	return a[i], true
}

// With returns the agent that has the model called name, or the usual one for "". No two of them
// have one of the same name.
func (a Agents) With(name string) (Agent, bool) {
	i := slices.IndexFunc(a, func(agent Agent) bool {
		return name == "" || slices.ContainsFunc(agent.Models(), func(model Model) bool { return model.Name == name })
	})
	if i < 0 {
		return nil, false
	}
	return a[i], true
}

// Free reports whether agent works with free models, which each project has to allow. Those of one
// agent all are, or none.
func Free(agent Agent) bool {
	models := agent.Models()
	return len(models) > 0 && models[0].Free
}

// Model is one that an agent can use.
type Model struct {
	// Name is what the agent's command takes, and For what it is good enough for.
	Name, For string
	// Free says that it costs nothing and needs no sign-in. Whoever offers it may use what it is sent.
	Free bool
}

// Talk is how qbs and an agent talk while it is at work.
type Talk struct {
	// Session is the conversation it carries on, or "" for a new one.
	Session string
	// Model is the one to use, and Effort how hard it thinks, each "" for the agent's usual one.
	Model, Effort string
	// Chosen returns what the user chose by now, or is nil where that cannot change. It holds
	// from the next message on.
	Chosen func() Choice
	// Memory is the folder inside where it keeps what it remembers about the project, or "" when
	// it is to remember nothing.
	Memory string
	// Listen waits for what the agent is told next. One that is at work hears it as soon as it
	// can. more is false when there is nothing more to say to it.
	Listen func() (message string, more bool)
	// Heard is told what the agent does, one thing after another. That it took a message is one
	// of them: whoever cuts it off knows by that which messages it never got to.
	Heard func(Heard)
}

// Heard is one thing that an agent did. Only what it is about is set.
type Heard struct {
	Session string
	// Took says that it began with the first message of Listen's that it had not taken yet.
	Took bool
	Step Step
	// Typing is the next bit of what it is saying. All of it follows as a Step.
	Typing string
	// Ended says that it did what it was told, and waits. Wrong is why it could not.
	Ended bool
	Wrong string
	// Measure comes by itself, with nothing else set.
	Measure *Measure
}

// ErrForgotten says that an agent does not have the conversation that it was to carry on.
var ErrForgotten = Trouble{Text: "The agent does not have this conversation any more. Start a new worker."}

// Terminal is the one that the user types on.
type Terminal struct {
	In       io.Reader
	Out, Err io.Writer
}

// FindNotes says where the notes are of the project whose code is in the folder project, as the
// notes feature does.
type FindNotes interface {
	Execute(project string) (shared.Notes, error)
}

// KeepNotes keeps a version of each of a project's notes as it is now, so that it can come back,
// and returns the paths of those that are too big for one, such as artifacts/ship/hull.png.
type KeepNotes interface {
	Execute(project Project) (tooBig []string, err error)
}

// CodeServer goes to the server that the code of a project comes from, which is its remote called
// origin.
type CodeServer interface {
	// Fetch gets what the server has that is new into the project in the folder dir.
	Fetch(ctx context.Context, dir string) error
	// Pack writes commit of the project in dir with its history, as Git packs it. What is missing in a
	// project that has only a part of its files comes from the server.
	Pack(ctx context.Context, dir, commit string, pack io.Writer) error
}

// BacklogDesk is where workers ask for what they may not write themselves.
type BacklogDesk interface {
	// For returns what answers worker, who works on project.
	For(project Project, worker Worker) (answer func(asked []byte) []byte)
}

// Rooms are the sandboxes of workers. Each holds a copy of one project, and is kept for the
// next worker.
type Rooms interface {
	// Open starts the sandbox called name for as long as ctx goes on, and makes it if there is none. It shares the notes of
	// project and what the agent called agent keeps of it, and nothing that is another agent's. When
	// project is empty it is for that agent's own command alone, which can write its sign-in there. It
	// fails with a Trouble that says so when sandboxes are not ready.
	Open(ctx context.Context, project Project, agent, name string) (Given, error)
	// OpenToSignIn makes one in which that agent's own command can sign in, and nothing else is
	// done. A browser on this computer reaches what the command listens with there.
	OpenToSignIn(ctx context.Context, agent, name string) error
	// Answer has answer say what qbs answers to each thing that the qbs in the sandbox asks,
	// until ctx ends.
	Answer(ctx context.Context, name string, answer func(asked []byte) []byte)
	// Put makes the copy in it what the bundle holds, without what an earlier worker left.
	Put(ctx context.Context, name string, bundle io.Reader) error
	// Take saves what the copy is now, and writes what is new since base to bundle.
	Take(ctx context.Context, name, base string, bundle io.Writer) error
	// PutLarge gives the copy in it the large files that archive holds, instead of those that an earlier
	// worker left. It is a tar archive in which each is called what LargeFile.At says.
	PutLarge(ctx context.Context, name string, archive io.Reader) error
	// TakeLarge writes such an archive with those of files that are in it. One that it has not is left out.
	TakeLarge(ctx context.Context, name string, files []LargeFile, archive io.Writer) error
	// Report reads the one that the worker left, and says whether there is one.
	Report(ctx context.Context, name string) (Report, bool, error)
	// Try runs command with sh on the copy in it, and returns how that ended. Of what it says
	// the end is kept.
	Try(ctx context.Context, name, command string) (said string, code int, err error)
	// Watch tells the space it has every few seconds, until ctx ends.
	Watch(ctx context.Context, name string, tell func(Space))
	// Grow gives it the memory or the disk that is in size and not 0. It fails when this
	// computer has no more.
	Grow(ctx context.Context, name string, size shared.SandboxSize) error
	// EndCommands ends what the agent in it runs at the moment, and not the agent, which then goes
	// on. It returns how many programs those were.
	EndCommands(ctx context.Context, name string) (int, error)
	// Again ends what runs in it, if anything, and starts it just as it is, to take work out. What it
	// could write is looked through only by the Close after that.
	Again(ctx context.Context, name string) error
	// Close stops it and keeps what is in it. It starts again with the memory it began with.
	Close(ctx context.Context, name string) error
	// Remove ends it with all that is in it. That there is none is no error.
	Remove(ctx context.Context, name string) error
	// Forget deletes what the agents kept for the workers of project, such as conversations. The
	// sandboxes that shared it are gone.
	Forget(project Project) error
	// Kept returns the names of those there are, and whether each runs.
	Kept(ctx context.Context) (map[string]bool, error)
}

// Code is a project's code and history on this computer. What a worker made is kept apart from
// it, and none of it runs here: no hook, no filter and no setting.
type Code interface {
	// Newest asks the project's code server for its staging branch. refusal says what the user
	// has to do first, or is "".
	Newest(ctx context.Context, project Project) (start Start, refusal string, err error)
	// Outline says what is in the project, without asking its code server.
	Outline(ctx context.Context, project Project) (Outline, error)
	// Pack writes the history up to commit to bundle.
	Pack(ctx context.Context, project Project, commit string, bundle io.Writer) error
	// Keep keeps what a worker made as one commit on base, and returns that, or "" when it
	// changed nothing.
	Keep(ctx context.Context, project Project, worker, base string, bundle io.Reader) (made string, changes []Change, err error)
	// Large returns the large files that commit points at, which a worker went on to from start or which is
	// start. here are those that it may have: this computer has them, and start points at them or a worker
	// made them. The others are away.
	Large(ctx context.Context, project Project, start, commit string) (here, away []LargeFile, err error)
	// PackLarge writes files, which are here, to an archive for Rooms.PutLarge.
	PackLarge(ctx context.Context, project Project, files []LargeFile, archive io.Writer) error
	// NewLarge returns the large files that made points at and start does not, for Rooms.TakeLarge. Those
	// that qbs kept already are not among them.
	NewLarge(ctx context.Context, project Project, start, made string) ([]LargeFile, error)
	// KeepLarge keeps those of files that archive has and that are what their pointers say.
	KeepLarge(ctx context.Context, project Project, files []LargeFile, archive io.Reader) error
	// Difference returns what w changed in the file at path, as Git writes it.
	Difference(ctx context.Context, project Project, w Worker, path string) (string, error)
	// BringIn puts what w made on the project's staging branch, as one commit.
	BringIn(ctx context.Context, project Project, w Worker) (Merged, error)
	// Copy writes the files as w left them to a new folder, without any of Git's own. refusal says
	// why it does not, or is "".
	Copy(ctx context.Context, project Project, w Worker) (folder, refusal string, err error)
}

// Outline is a project at a glance.
type Outline struct {
	// Branch is where finished work goes, or "" when there is no history yet.
	Branch string
	Files  []string
	// Latest has the latest steps in its history, the newest first.
	Latest []string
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
	// Served returns what is kept of serving project, which is empty before the first time.
	Served(project Project) (Served, error)
	SaveServed(project Project, served Served) error
	// Workers returns those of project, the oldest first.
	Workers(project Project) ([]Worker, error)
	// Worker returns the one called id, or an error matching fs.ErrNotExist.
	Worker(project Project, id string) (Worker, error)
	// Add keeps a new one, which gets its ID.
	Add(project Project, worker Worker) (Worker, error)
	// Update changes the worker called id, one change at a time, and returns it. When change
	// returns false, it stays as it was.
	Update(project Project, id string, change func(*Worker) bool) (Worker, error)
	// Account returns that of the agent called name, which is empty before it was asked.
	Account(name string) (Account, error)
	// UpdateAccount changes it, one change at a time.
	UpdateAccount(name string, change func(*Account)) error
	// AtOnce returns how many workers work at a time, of all projects together, and SaveAtOnce
	// changes that.
	AtOnce() (int, error)
	SaveAtOnce(n int) error
	// FreeModels returns whether the user allowed them to work on project, and SaveFreeModels
	// changes that.
	FreeModels(project Project) (bool, error)
	SaveFreeModels(project Project, allowed bool) error
	// Counted returns what the chat and workers of project used on the last day that they used
	// something.
	Counted(project Project) (Counts, error)
	// Count changes that, one change at a time.
	Count(project Project, change func(*Counts)) error
	// Chat returns that of project, which is empty before the first message.
	Chat(project Project) (Chat, error)
	// UpdateChat changes it, one change at a time, and returns it.
	UpdateChat(project Project, change func(*Chat)) (Chat, error)
	// Projects returns those that have a lane.
	Projects() ([]Project, error)
	// Gone reports whether the folder of the project's code is not there any more.
	Gone(project Project) bool
	// Forget deletes the copies that were made for the user to look at.
	Forget(project Project) error
}

// Shift knows which workers this qbs runs.
type Shift interface {
	// Serve says that this qbs runs workers of the projects in folder, from now until Close or
	// its end.
	Serve(folder string)
	// Elsewhere reports whether another qbs does.
	Elsewhere(folder string) bool
	// Closing says that this qbs is about to end its workers and take back what Serve said.
	Closing()
	// AwaitClosed returns once no other qbs is at that for folder, or ctx ends.
	AwaitClosed(ctx context.Context, folder string)
	// AtWork counts the workers that this qbs runs, those that wait for their turn too.
	AtWork() int
	// Begin says that the worker called id is at work from now on. When its work before is not
	// all over yet, that comes first.
	Begin(project Project, id string)
	// Hold keeps the worker called id for whoever brings in its work or tells it something, one
	// at a time, until they call release.
	Hold(project Project, id string) (release func())
	// Full reports whether another worker would have to wait for its turn.
	Full() bool
	// Look has those that wait for their turn look again, since more may work at once now.
	Look()
	// Work waits for the turn of the worker, who is the agent called agent, first come first served,
	// and returns what it works with. The caller calls its End when nothing of it runs any more.
	Work(project Project, id, agent string) Turn
	// Ring says that there is a message for that worker.
	Ring(project Project, id string)
	// Visit returns a sandbox of project and agent that no worker has, to try something in, for as
	// long as ctx goes on. It waits for no turn.
	Visit(ctx context.Context, project Project, agent string) Turn
	// Sandbox names the one that the worker has, or returns "" when it is not at work here.
	Sandbox(project Project, id string) string
	// On reports whether that worker is at work here, or anything of project when id is "".
	On(project Project, id string) bool
	// End ends the work of one worker, or of all of project when id is "", or of all there are
	// when project is empty too, and waits until nothing of it runs any more.
	End(project Project, id string)
	// Close ends all there are, as End does, with ErrClosing as the cause, and takes back
	// what Serve said.
	Close()
}

// Turn is the work of one worker.
type Turn struct {
	// Ctx is how long it may go on. Its cause is ErrClosing when qbs closes.
	Ctx context.Context
	// Sandbox is one that nobody else has, or "" when the work ended before its turn came.
	Sandbox string
	// Problem is why qbs cannot tell which sandboxes hold work that is not saved. Sandbox is ""
	// then, since any of them may.
	Problem error
	// Rung says that there is a message.
	Rung <-chan struct{}
	End  func()
}
