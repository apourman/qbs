package domain

import (
	"context"
	"fmt"
	"strings"
)

// Served is what is kept of a project that the user can open at an address on this computer: what
// runs there, and at which port, so that the address is the same the next time.
type Served struct {
	// Command starts its server, or is "" for plain web files.
	Command string
	// Listens is the port that the server listens on in its sandbox, and Port the one here.
	Listens, Port int
	// Why says why it does not run when it should, or is "".
	Why string
}

// plainPort is where qbs's own server of plain web files listens in its sandbox.
const plainPort = 8000

// Serve has s run command from now on. The refusal says why it cannot, or is "".
func (s *Served) Serve(command string, listens int) (refusal string) {
	command = strings.TrimSpace(command)
	switch {
	case command == "":
		listens = plainPort
	case listens < 1 || listens > 65535:
		return "Say which port the server listens on."
	}
	s.Command, s.Listens, s.Why = command, listens, ""
	return ""
}

// servedName is the name of the project in its address and in that of its sandbox.
func (p Project) servedName() string {
	return strings.TrimSuffix(strings.TrimPrefix(p.sandboxes(), "qbs-"), "-")
}

// Address is where the user opens the project that is served at port. Each project has a name of
// its own, since a browser keeps cookies by name whatever the port: what runs there gets neither
// qbs's nor another project's.
func (p Project) Address(port int) string {
	return fmt.Sprintf("http://%s.localhost:%d/", p.servedName(), port)
}

// serving is what the name of the sandbox that serves the project starts with.
func (p Project) serving() string { return p.sandboxes() + "at-" }

// ServingSandbox names the sandbox in which the project is served. A sandbox keeps the ports it
// was made with, so each pair of ports has its own name.
func (p Project) ServingSandbox(port, listens int) string {
	return fmt.Sprintf("%s%d-%d", p.serving(), port, listens)
}

// Serves reports whether the sandbox called name is one that serves the project.
func (p Project) Serves(name string) bool { return strings.HasPrefix(name, p.serving()) }

// ServingState is how serving a project is coming on. "" is that nothing is served.
type ServingState string

const (
	Starting  ServingState = "starting"
	Up        ServingState = "running"
	NotServed ServingState = "failed"
)

// Serving is what the user sees of a project that is served.
type Serving struct {
	State ServingState
	// Address is where to open it, Note what a start is at or what lacks while it runs, and Why why it
	// does not run.
	Address, Note, Why string
}

// Servers knows which projects this qbs serves.
type Servers interface {
	// Begin ends what served project before, waits until it is over, and serves it from now on.
	Begin(project Project) Server
	// Changed says that the project has new work.
	Changed(project Project)
	// End stops serving project, and Close all there are. Both wait until it is over.
	End(project Project)
	Close()
	// Now says how serving project is coming on, or that nothing of this qbs serves it.
	Now(project Project) (state ServingState, note string, on bool)
}

// Server is the serving of one project.
type Server struct {
	// Ctx is how long it goes on, and Changed says that there is new work.
	Ctx     context.Context
	Changed <-chan struct{}
	// Report says how it is coming on.
	Report func(state ServingState, note string)
	End    func()
}

// Stages are the sandboxes in which projects are served. One gets nothing of this computer's but
// a port, which only this computer reaches, and a disk of its own for what Docker keeps.
type Stages interface {
	// Port returns wanted when nothing has it, and otherwise a free one.
	Port(wanted int) (int, error)
	// Open starts the sandbox that serves project at served's ports, and makes it if there is
	// none. It returns its name.
	Open(ctx context.Context, project Project, served Served) (string, error)
	// Run runs served's server on the copy in it until it ends or ctx does, and returns the end of
	// what it said. Meanwhile this computer reaches the server at address, and by no other name.
	Run(ctx context.Context, name, address string, served Served) (said string, err error)
	// Answers reports whether something answers at address.
	Answers(ctx context.Context, address string) bool
	// Discard deletes the disk of project. Its sandbox is gone.
	Discard(project Project) error
}
