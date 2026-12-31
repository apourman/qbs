package usecases_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	lanefiles "github.com/apourman/qbs/core/lanes/data"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// servers counts who was told of new work and who was stopped.
type servers struct {
	lanes.Servers
	changed, ended int
}

func (s *servers) Changed(lanes.Project) { s.changed++ }
func (s *servers) End(lanes.Project)     { s.ended++ }

// stages are sandboxes whose server answers unless it ends first.
type stages struct {
	lanes.Stages
	// full is how often there is no memory, and fails what the server says when it ends at once.
	full  int
	fails string
	ran   chan string
}

func (s *stages) Port(wanted int) (int, error) { return max(wanted, 4100), nil }
func (s *stages) Open(_ context.Context, project lanes.Project, served lanes.Served) (string, error) {
	if s.full > 0 {
		s.full--
		return "", shared.NoRoom("Only 1 GB is free.")
	}
	return project.ServingSandbox(served.Port, served.Listens), nil
}
func (s *stages) Run(ctx context.Context, _, _ string, served lanes.Served) (string, error) {
	s.ran <- served.Command
	if s.fails != "" {
		return s.fails, nil
	}
	<-ctx.Done()
	return "", nil
}
func (s *stages) Answers(context.Context, string) bool { return s.fails == "" }
func (s *stages) Discard(lanes.Project) error          { return nil }

func (s *shelf) Served(lanes.Project) (lanes.Served, error) { return s.served, nil }
func (s *shelf) SaveServed(_ lanes.Project, served lanes.Served) error {
	s.served = served
	return nil
}

// newest is code with one version, and copied rooms that take it.
type newest struct{ lanes.Code }

func (newest) Newest(context.Context, lanes.Project) (lanes.Start, string, error) {
	return lanes.Start{Commit: "abc"}, "", nil
}
func (newest) Pack(_ context.Context, _ lanes.Project, _ string, bundle io.Writer) error {
	_, err := io.WriteString(bundle, "history")
	return err
}

func (newest) Large(context.Context, lanes.Project, string, string) (here, away []lanes.LargeFile, err error) {
	return nil, nil, nil
}

type copied struct{ lanes.Rooms }

func (copied) Put(_ context.Context, _ string, bundle io.Reader) error {
	_, err := io.ReadAll(bundle)
	return err
}
func (copied) Close(context.Context, string) error { return nil }

func TestAProjectIsServedUntilItIsStoppedAndStartsAgainOnNewWork(t *testing.T) {
	kept, on, ran := &shelf{}, &lanefiles.Servers{}, make(chan string, 4)
	serve := usecases.NewServeProjectUseCase(kept, on, &stages{ran: ran}, newest{}, copied{})
	settled, over := make(chan lanes.Serving, 1), make(chan error, 1)
	go func() {
		over <- serve.Execute(usecases.ServeProjectInput{Project: harbor, Command: "npm start", Listens: 3000, Settled: func(s lanes.Serving) { settled <- s }})
	}()
	up := <-settled
	if up.State != lanes.Up || up.Address != harbor.Address(4100) || <-ran != "npm start" {
		t.Fatalf("it came to %+v", up)
	}
	show := usecases.NewShowServedUseCase(kept, on)
	if shown, err := show.Execute(harbor); err != nil || shown.State != lanes.Up || shown.Address != up.Address {
		t.Errorf("it shows %+v, %v", shown, err)
	}
	on.Changed(harbor)
	select {
	case <-ran:
	case <-time.After(machine.Patience):
		t.Fatal("new work did not start it again")
	}
	if err := usecases.NewStopServingUseCase(kept, on).Execute(usecases.StopServingInput{Project: harbor}); err != nil {
		t.Fatal(err)
	}
	if err := <-over; err != nil {
		t.Fatal(err)
	}
	if shown, _ := show.Execute(harbor); shown != (lanes.Serving{}) || kept.served.Port != 4100 {
		t.Errorf("after stopping it shows %+v, and keeps %+v", shown, kept.served)
	}
}

func TestWhatDoesNotStartSaysWhy(t *testing.T) {
	for name, c := range map[string]struct {
		missing, command string
		listens          int
		fails, why       string
	}{
		"the server ends":  {command: "npm start", listens: 3000, fails: "npm: not found", why: "npm: not found"},
		"no port is named": {command: "npm start", why: "which port"},
		"cannot be built":  {missing: "Windows", why: "sandbox"},
	} {
		kept, on := &shelf{lane: lanes.Lane{Missing: c.missing}}, &lanefiles.Servers{}
		var came lanes.Serving
		err := usecases.NewServeProjectUseCase(kept, on, &stages{fails: c.fails, ran: make(chan string, 1)}, newest{}, copied{}).Execute(
			usecases.ServeProjectInput{Project: harbor, Command: c.command, Listens: c.listens, Settled: func(s lanes.Serving) { came = s }})
		if err != nil || came.State != lanes.NotServed || !strings.Contains(came.Why, c.why) {
			t.Errorf("%s: %+v, %v", name, came, err)
		}
		if shown, _ := usecases.NewShowServedUseCase(kept, on).Execute(harbor); c.fails != "" && !strings.Contains(shown.Why, c.why) {
			t.Errorf("%s: the page shows %+v", name, shown)
		}
	}
}

func TestItWaitsForMemoryAndSaysSo(t *testing.T) {
	kept, on := &shelf{}, &lanefiles.Servers{}
	settled := make(chan lanes.Serving, 1)
	over := make(chan error, 1)
	serve := usecases.NewServeProjectUseCase(kept, on, &stages{full: 1, ran: make(chan string, 1)}, newest{}, copied{})
	go func() {
		over <- serve.Execute(usecases.ServeProjectInput{Project: harbor, Settled: func(s lanes.Serving) { settled <- s }})
	}()
	if came := <-settled; came.State != lanes.Starting || !strings.Contains(came.Note, "1 GB") {
		t.Errorf("it says %+v", came)
	}
	on.Close()
	if err := <-over; err != nil {
		t.Fatal(err)
	}
}

func TestBringingWorkInTellsWhatIsServed(t *testing.T) {
	on := &servers{}
	kept := &shelf{workers: []lanes.Worker{ready("1")}}
	if _, err := usecases.NewBringInWorkUseCase(kept, &crew{}, merges{}, on).Execute(t.Context(), usecases.BringInWorkInput{Project: harbor, ID: "1"}); err != nil || on.changed != 1 {
		t.Errorf("it was told %d times, %v", on.changed, err)
	}
}
