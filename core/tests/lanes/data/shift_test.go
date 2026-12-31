package data_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/apourman/qbs/core/lanes/data"
	"github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestAWorkerThatCarriesOnWaitsUntilItsWorkBeforeIsOver(t *testing.T) {
	var shift data.Shift
	project := domain.Project{Name: "harbor", Code: "/work/harbor"}
	shift.Begin(project, "1")
	before := shift.Work(project, "1", "Claude")
	// It said that it finished, and its sandbox is still being closed.
	shift.Begin(project, "1")
	turns := make(chan domain.Turn, 1)
	go func() { turns <- shift.Work(project, "1", "Claude") }()
	shift.Begin(project, "2")
	if other := shift.Work(project, "2", "Claude"); other.Sandbox == before.Sandbox {
		t.Error("another worker got the sandbox that is being closed")
	}
	select {
	case <-turns:
		t.Fatal("it began in a sandbox that is being closed")
	case <-time.After(50 * time.Millisecond):
	}
	before.End()
	turn := <-turns
	if turn.Sandbox == "" || !shift.On(project, "1") {
		t.Errorf("it has the sandbox %q, and is at work: %v", turn.Sandbox, shift.On(project, "1"))
	}
	turn.End()
	if shift.On(project, "1") {
		t.Error("it is at work after its end")
	}
}

func TestThreeWorkersAtOnceAndAStoppedOneGetsNoTurn(t *testing.T) {
	var shift data.Shift
	project := domain.Project{Name: "harbor", Code: "/work/harbor"}
	for _, id := range []string{"1", "2", "3", "4"} {
		shift.Begin(project, id)
	}
	first := shift.Work(project, "1", "Claude")
	shift.Work(project, "2", "Claude")
	shift.Work(project, "3", "Claude")
	turns := make(chan domain.Turn, 1)
	go func() { turns <- shift.Work(project, "4", "Claude") }()
	select {
	case <-turns:
		t.Fatal("four work at once")
	case <-time.After(50 * time.Millisecond):
	}
	first.End()
	fourth := <-turns
	if fourth.Sandbox != first.Sandbox {
		t.Errorf("it got %q, and %q is free", fourth.Sandbox, first.Sandbox)
	}
	shift.Begin(project, "5")
	go func() { turns <- shift.Work(project, "5", "Claude") }()
	go shift.End(project, "5")
	if fifth := <-turns; fifth.Sandbox != "" {
		t.Errorf("one that was stopped got %q", fifth.Sandbox)
	}
}

func TestWorkComesInOnceWhoeverAsks(t *testing.T) {
	l := newLane(t)
	id := l.start("001-crane", "!run echo crane >crane.txt", allChecked)
	l.run(id)
	var both sync.WaitGroup
	refused := make(chan string, 2)
	for range 2 {
		both.Go(func() {
			brought, err := usecases.NewBringInWorkUseCase(l.kept, l.shift, l.code, &data.Servers{}).Execute(t.Context(), usecases.BringInWorkInput{Project: l.project, ID: id})
			if err != nil {
				t.Error(err)
			}
			refused <- brought.Merged.Refusal
		})
	}
	both.Wait()
	if first, second := <-refused, <-refused; (first == "") == (second == "") {
		t.Errorf("the answers are %q and %q", first, second)
	}
}

func TestTheNumberAtOnceIsTheUsersAndTheFirstToWaitIsTheNext(t *testing.T) {
	kept := data.Folder{Dir: t.TempDir()}
	shift := data.Shift{Most: kept.AtOnce}
	choose := func(n int) {
		t.Helper()
		if refusal, err := usecases.NewChooseAtOnceUseCase(&kept, &shift).Execute(n); refusal != "" || err != nil {
			t.Fatal(refusal, err)
		}
	}
	if n, err := kept.AtOnce(); err != nil || n != domain.UsualAtOnce {
		t.Errorf("at first %d work at once, %v", n, err)
	}
	if refusal, _ := usecases.NewChooseAtOnceUseCase(&kept, &shift).Execute(0); refusal == "" {
		t.Error("nobody may work")
	}
	choose(1)
	project := domain.Project{Name: "harbor", Code: "/work/harbor"}
	turns := make(chan string, 4)
	shift.Begin(project, "1")
	one := shift.Work(project, "1", "Claude")
	ends := map[string]func(){}
	for _, id := range []string{"2", "3", "4"} {
		shift.Begin(project, id)
		before := shift.Full()
		go func() {
			turn := shift.Work(project, id, "Claude")
			ends[id] = turn.End
			turns <- id
		}()
		if !before {
			t.Error("there is room beside the only one that may work")
		}
		time.Sleep(30 * time.Millisecond) // so that it is the next in the row
	}
	one.End()
	if id := <-turns; id != "2" {
		t.Errorf("%s comes before 2", id)
	}
	choose(2)
	if id := <-turns; id != "3" {
		t.Errorf("%s comes before 3", id)
	}
	select {
	case id := <-turns:
		t.Errorf("%s works as a third one", id)
	case <-time.After(50 * time.Millisecond):
	}
	ends["2"]()
	if id := <-turns; id != "4" {
		t.Errorf("%s comes before 4", id)
	}
}

func TestASandboxWithUnsavedWorkIsOnlyItsWorkers(t *testing.T) {
	project := domain.Project{Name: "harbor", Code: "/work/harbor"}
	shift := data.Shift{Most: func() (int, error) { return 5, nil }, Workers: func(domain.Project) ([]domain.Worker, error) {
		return []domain.Worker{{ID: "1", State: domain.Failed, Sandbox: project.Sandbox(1)}, {ID: "7", State: domain.Stopped, Sandbox: project.Sandbox(3)},
			{ID: "9", State: domain.Failed, Agent: "Codex", Sandbox: project.SandboxOf("Codex", 1)}}, nil
	}}
	sandbox := func(id, agent string) string {
		shift.Begin(project, id)
		return shift.Work(project, id, agent).Sandbox
	}
	if got := sandbox("8", "Codex"); got != project.SandboxOf("Codex", 2) {
		t.Errorf("another worker of the other agent gets %q", got)
	}
	if got := sandbox("9", "Codex"); got != project.SandboxOf("Codex", 1) {
		t.Errorf("the worker of the other agent gets %q, not its own", got)
	}
	if got := sandbox("2", "Claude"); got != project.Sandbox(2) {
		t.Errorf("another worker gets %q", got)
	}
	if got := shift.Visit(t.Context(), project, "Claude").Sandbox; got != project.Sandbox(4) {
		t.Errorf("a check gets %q", got)
	}
	if got := sandbox("7", "Claude"); got != project.Sandbox(3) {
		t.Errorf("the worker gets %q, not its own", got)
	}
}

// Writing a worker may ask the shift while another reads them for its sandbox.
func TestReadingTheWorkersHoldsUpNobodyWhoAsksTheShift(t *testing.T) {
	project := domain.Project{Name: "harbor", Code: "/work/harbor"}
	var shift data.Shift
	shift.Workers = func(domain.Project) ([]domain.Worker, error) {
		shift.On(project, "2")
		return nil, errors.New("one of them cannot be read")
	}
	shift.Begin(project, "1")
	if turn := shift.Work(project, "1", "Claude"); turn.Sandbox != "" || turn.Problem == nil {
		t.Errorf("it got %q, %v", turn.Sandbox, turn.Problem)
	}
}

// A qbs that stops gives up its address before its workers are saved, so the one that starts
// there must wait for that, or nobody would save what is left until it starts again.
func TestTheNextQbsWaitsForOneThatCloses(t *testing.T) {
	locks, folder := t.TempDir(), "/work"
	old, next := &data.Shift{Locks: locks}, &data.Shift{Locks: locks}
	t.Cleanup(next.Close)
	project := domain.Project{Name: "harbor", Code: "/work/harbor"}
	old.Serve(folder)
	old.Begin(project, "1")
	turn := old.Work(project, "1", "Claude")
	old.Closing()
	next.Serve(folder)
	waited := make(chan struct{})
	go func() { defer close(waited); next.AwaitClosed(t.Context(), folder) }()
	closed := make(chan struct{})
	go func() { defer close(closed); old.Close() }()
	<-turn.Ctx.Done() // it is being saved
	select {
	case <-waited:
		t.Fatal("the next one goes on while the work is being saved")
	case <-time.After(200 * time.Millisecond):
	}
	turn.End()
	<-closed
	select {
	case <-waited:
	case <-time.After(machine.Patience):
		t.Fatal("the next one waits for one that has closed")
	}
	if next.Elsewhere(folder) {
		t.Error("the one that closed is still seen")
	}
	// One that serves and does not close holds nobody up.
	other := &data.Shift{Locks: locks}
	t.Cleanup(other.Close)
	other.Serve(folder)
	next.AwaitClosed(t.Context(), folder)
}

func TestAtWorkCountsEveryWorkerOnce(t *testing.T) {
	var shift data.Shift
	project := domain.Project{Name: "harbor", Code: "/work/harbor"}
	shift.Begin(project, "1")
	before := shift.Work(project, "1", "Claude")
	shift.Begin(project, "1") // it carries on, while its work before ends
	visit := shift.Visit(t.Context(), project, "Claude")
	shift.Begin(project, "2") // it waits for its turn
	if n := shift.AtWork(); n != 2 {
		t.Errorf("%d workers are at work, want 2", n)
	}
	before.End()
	visit.End()
}
