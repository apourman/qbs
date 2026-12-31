package usecases

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ServeProjectInput says what to run at the project's address.
type ServeProjectInput struct {
	Project lanes.Project
	// Command starts a server of the project's own, which listens on the port Listens. "" serves
	// its plain web files.
	Command string
	Listens int
	// Settled is told once how it came on: it runs, it does not, or it waits for memory.
	Settled func(lanes.Serving)
}

// ServeProjectUseCase runs a project in a sandbox of its own, at an address on this computer.
type ServeProjectUseCase struct {
	lanes   lanes.Lanes
	servers lanes.Servers
	stages  lanes.Stages
	code    lanes.Code
	rooms   lanes.Rooms
}

// NewServeProjectUseCase returns the use case over stages.
func NewServeProjectUseCase(kept lanes.Lanes, servers lanes.Servers, stages lanes.Stages, code lanes.Code, rooms lanes.Rooms) ServeProjectUseCase {
	return ServeProjectUseCase{kept, servers, stages, code, rooms}
}

var (
	// serverStarts is how long a server has to answer, installing what it needs included, and
	// serverAsked how often qbs looks.
	serverStarts = 5 * time.Minute
	serverAsked  = 300 * time.Millisecond
)

// Execute returns when the project is not served any more. It starts from the newest version,
// and again when new work is brought in.
func (u ServeProjectUseCase) Execute(in ServeProjectInput) error {
	var once sync.Once
	settle := func(serving lanes.Serving) {
		once.Do(func() { in.Settled(serving) })
	}
	defer settle(lanes.Serving{}) // it was stopped before it came to anything
	fail := func(why string) { settle(lanes.Serving{State: lanes.NotServed, Why: why}) }

	lane, err := u.lanes.Lane(in.Project)
	if err != nil {
		return err
	}
	if lane.Missing != "" {
		fail("The project can't be built in a sandbox, so it can't run there either.")
		return nil
	}
	// What cannot start leaves what runs as it is.
	if refusal := new(lanes.Served).Serve(in.Command, in.Listens); refusal != "" {
		fail(refusal)
		return nil
	}
	server := u.servers.Begin(in.Project)
	defer server.End()
	served, err := u.lanes.Served(in.Project)
	if err != nil {
		return err
	}
	served.Serve(in.Command, in.Listens)
	if served.Port, err = u.stages.Port(served.Port); err != nil {
		return err
	}
	if err := u.lanes.SaveServed(in.Project, served); err != nil {
		return err
	}
	for server.Ctx.Err() == nil {
		why := u.run(server, in.Project, served, settle)
		if why == "" {
			continue // there is new work, or it is to stop
		}
		if server.Ctx.Err() != nil {
			break
		}
		served.Why = why
		err = u.lanes.SaveServed(in.Project, served)
		fail(why)
		return err
	}
	return nil
}

// run serves the newest version until there is a newer one or it is to stop, and then returns "".
// Otherwise it returns why the project does not run.
func (u ServeProjectUseCase) run(server lanes.Server, project lanes.Project, served lanes.Served, settle func(lanes.Serving)) (why string) {
	ctx := server.Ctx
	address := project.Address(served.Port)
	server.Report(lanes.Starting, "Looking for the newest version of the project")
	select {
	case <-server.Changed: // which what comes next has
	default:
	}
	start, refusal, err := u.code.Newest(ctx, project)
	if err != nil || refusal != "" {
		return reason(refusal, err)
	}
	var sandbox string
	for {
		server.Report(lanes.Starting, "Starting its sandbox")
		sandbox, err = u.stages.Open(ctx, project, served)
		full, no := errors.AsType[shared.NoRoom](err)
		if !no {
			break
		}
		note := "Waiting for free memory. " + full.Error()
		server.Report(lanes.Starting, note)
		settle(lanes.Serving{State: lanes.Starting, Address: address, Note: note})
		select {
		case <-time.After(memoryAgain):
		case <-ctx.Done():
			return ""
		}
	}
	if err != nil {
		return reason("", err)
	}
	defer func() { _ = u.rooms.Close(context.WithoutCancel(ctx), sandbox) }()
	server.Report(lanes.Starting, "Copying the project into it")
	if err := through(
		func(bundle io.Writer) error { return u.code.Pack(ctx, project, start.Commit, bundle) },
		func(bundle io.Reader) error { return u.rooms.Put(ctx, sandbox, bundle) },
	); err != nil {
		return reason("", err)
	}
	server.Report(lanes.Starting, "Starting it")

	running, stop := context.WithCancel(ctx)
	ended := make(chan string, 1)
	go func() {
		said, err := u.stages.Run(running, sandbox, served)
		if err != nil {
			said = strings.TrimSpace(said + "\n" + err.Error())
		}
		ended <- said
	}()
	over := false
	defer func() {
		stop()
		if !over {
			<-ended
		}
	}()
	late := time.After(serverStarts)
	for up := false; !up; {
		select {
		case <-ctx.Done():
			return ""
		case <-server.Changed:
			return ""
		case said := <-ended:
			over = true
			return "It ended before anything answered.\n" + said
		case <-late:
			stop()
			over = true
			return fmt.Sprintf("Nothing answered on port %d within %d minutes.\n%s", served.Listens, int(serverStarts.Minutes()), <-ended)
		case <-time.After(serverAsked):
			up = u.stages.Answers(running, address)
		}
	}
	server.Report(lanes.Up, "")
	settle(lanes.Serving{State: lanes.Up, Address: address})
	select {
	case <-ctx.Done():
	case <-server.Changed:
	case said := <-ended:
		over = true
		return "It stopped by itself.\n" + said
	}
	return ""
}

// reason is what keeps a project from running, and never "".
func reason(refusal string, err error) string {
	if refusal != "" {
		return refusal
	}
	return err.Error()
}
