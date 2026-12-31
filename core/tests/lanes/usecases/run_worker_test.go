package usecases_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

var harbor = lanes.Project{Name: "harbor", Code: "/work/harbor"}

// memory keeps one lane.
type memory struct {
	lanes.Lanes
	lane   lanes.Lane
	worker lanes.Worker
}

func (m *memory) Lane(lanes.Project) (lanes.Lane, error)             { return m.lane, nil }
func (m *memory) SaveLane(_ lanes.Project, lane lanes.Lane) error    { m.lane = lane; return nil }
func (m *memory) Chat(lanes.Project) (lanes.Chat, error)             { return lanes.Chat{}, nil }
func (m *memory) Worker(lanes.Project, string) (lanes.Worker, error) { return m.worker, nil }
func (m *memory) Update(_ lanes.Project, _ string, change func(*lanes.Worker) bool) (lanes.Worker, error) {
	change(&m.worker)
	return m.worker, nil
}

// always is a Shift whose worker the user stops when stop is there.
type always struct {
	lanes.Shift
	stop bool
}

func (always) Full() bool { return false }
func (a always) Work(project lanes.Project, _, _ string) lanes.Turn {
	ctx, stop := context.WithCancel(context.Background())
	if a.stop {
		time.AfterFunc(20*time.Millisecond, stop)
	}
	return lanes.Turn{Ctx: ctx, Sandbox: project.Sandbox(1), End: stop}
}

// room is a sandbox that has the spaces, one after another, while the agent works.
type room struct {
	lanes.Rooms
	// lost is why its work cannot be saved.
	lost   error
	spaces []lanes.Space
	grew   []shared.SandboxSize
	// noMemory says that this computer has none to give.
	noMemory bool
	report   lanes.Report
	there    bool
	told     chan struct{}
	closed   bool
	// watching is what the sandbox is watched for, and watched whether it still was when the
	// work was saved.
	watching context.Context
	watched  bool
}

func (r *room) Open(context.Context, lanes.Project, string, string) (lanes.Given, error) {
	return lanes.Given{}, nil
}
func (*room) Answer(context.Context, string, func([]byte) []byte) {}

type noDesk struct{}

func (noDesk) For(lanes.Project, lanes.Worker) func([]byte) []byte { return nil }
func (r *room) Put(_ context.Context, _ string, bundle io.Reader) error {
	_, err := io.Copy(io.Discard, bundle)
	return err
}
func (r *room) Take(_ context.Context, _, _ string, bundle io.Writer) error {
	r.watched = r.watching.Err() == nil
	if r.lost != nil {
		return r.lost
	}
	_, err := io.WriteString(bundle, "made")
	return err
}
func (r *room) Report(context.Context, string) (lanes.Report, bool, error) {
	return r.report, r.there, nil
}
func (r *room) Watch(ctx context.Context, _ string, tell func(lanes.Space)) {
	r.watching = ctx
	for _, space := range r.spaces {
		tell(space)
	}
	close(r.told)
}
func (r *room) Grow(_ context.Context, _ string, size shared.SandboxSize) error {
	if r.noMemory && size.Memory != 0 {
		return shared.NoRoom("There is no room.")
	}
	r.grew = append(r.grew, size)
	return nil
}
func (r *room) Close(context.Context, string) error { r.closed = true; return nil }

type gitless struct{ lanes.Code }

func (gitless) Newest(context.Context, lanes.Project) (lanes.Start, string, error) {
	return lanes.Start{Branch: "next", Commit: "abc"}, "", nil
}
func (gitless) Pack(_ context.Context, _ lanes.Project, _ string, bundle io.Writer) error {
	_, err := io.WriteString(bundle, "project")
	return err
}
func (gitless) Keep(_ context.Context, _ lanes.Project, _, _ string, bundle io.Reader) (string, []lanes.Change, error) {
	data, err := io.ReadAll(bundle)
	return string(data), []lanes.Change{{Path: "main.go"}}, err
}

func (gitless) Large(context.Context, lanes.Project, string, string) (here, away []lanes.LargeFile, err error) {
	return nil, nil, nil
}
func (gitless) NewLarge(context.Context, lanes.Project, string, string) ([]lanes.LargeFile, error) {
	return nil, nil
}

type agent struct {
	lanes.Agent
	room *room
	ends error
}

func (agent) Name() string                                   { return "Claude" }
func (agent) SignedIn(context.Context, string) (bool, error) { return true, nil }
func (agent) Models() []lanes.Model                          { return nil }
func (a agent) Work(context.Context, string, lanes.Talk) error {
	<-a.room.told
	return a.ends
}

func run(t *testing.T, r *room, ends error) *memory {
	t.Helper()
	r.told = make(chan struct{})
	kept := &memory{worker: lanes.Worker{ID: "1", Item: "001-crane", State: lanes.Working}}
	if _, err := usecases.NewRunWorkerUseCase(kept, always{}, &bells{}, gitless{}, r, noDesk{}, lanes.Agents{agent{room: r, ends: ends}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if !r.closed {
		t.Error("its sandbox still runs")
	}
	if !r.watched {
		t.Error("its sandbox could not grow while the work was saved")
	}
	return kept
}

func TestASandboxGetsMoreBeforeItIsFull(t *testing.T) {
	low := lanes.Space{Disk: 32000, DiskFree: 3000, Memory: 3900, MemoryFree: 100, MostMemory: 8}
	r := &room{spaces: []lanes.Space{low}, there: true, report: lanes.Report{Checked: []string{"tests"}}}
	if kept := run(t, r, nil); kept.worker.WaitsForCheck() {
		t.Errorf("it waits for a check: %+v", kept.worker.Report)
	}
	if !slices.Equal(r.grew, []shared.SandboxSize{{Disk: 48}, {Memory: 6}}) {
		t.Errorf("it got %+v", r.grew)
	}
	// Without memory to give, it still gets disk.
	r = &room{spaces: []lanes.Space{low}, noMemory: true, there: true}
	if run(t, r, nil); !slices.Equal(r.grew, []shared.SandboxSize{{Disk: 48}}) {
		t.Errorf("without memory it got %+v", r.grew)
	}
}

func TestAFullDiskIsNamedAsTheReason(t *testing.T) {
	full := []lanes.Space{{Disk: 32000, DiskFree: 0, Memory: 3900, MemoryFree: 2000, MostMemory: 8}}
	kept := run(t, &room{spaces: full}, errors.New("the installer gave up"))
	if kept.worker.State != lanes.Failed || !strings.HasPrefix(kept.worker.Trouble.Text, "The disk of its sandbox was full.") {
		t.Errorf("it is %+v", kept.worker)
	}
	// One that says that all went well is not believed.
	kept = run(t, &room{spaces: full, there: true, report: lanes.Report{Checked: []string{"tests"}}}, nil)
	if !kept.worker.WaitsForCheck() {
		t.Errorf("it is %+v", kept.worker)
	}
}

func TestAWorkersReportHoldsForItsProject(t *testing.T) {
	kept := run(t, &room{there: true, report: lanes.Report{Missing: "Windows"}}, nil)
	if kept.lane.Missing != "Windows" {
		t.Errorf("the lane knows %+v", kept.lane)
	}
	if kept = run(t, &room{}, nil); kept.lane.Known {
		t.Error("a worker without a report told something")
	}
}

// stoppable works until somebody stops it.
type stoppable struct{ agent }

func (stoppable) Work(ctx context.Context, _ string, _ lanes.Talk) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestAStoppedWorkerSaysWhenItsWorkIsLost(t *testing.T) {
	for name, c := range map[string]struct {
		lost  error
		state lanes.State
		says  string
	}{"saved": {nil, lanes.Stopped, ""}, "lost": {errors.New("no more room"), lanes.Failed, "no more room"}} {
		r := &room{lost: c.lost, told: make(chan struct{})}
		kept := &memory{worker: lanes.Worker{ID: "1", State: lanes.Working}}
		if _, err := usecases.NewRunWorkerUseCase(kept, always{stop: true}, &bells{}, gitless{}, r, noDesk{}, lanes.Agents{stoppable{agent{room: r}}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
			t.Fatal(err)
		}
		if kept.worker.State != c.state || kept.worker.Trouble.Text != c.says {
			t.Errorf("%s: it is %s, and says %q", name, kept.worker.State, kept.worker.Trouble.Text)
		}
	}
}

// paints is a Code whose workers made a large file, and keptIn a sandbox that cannot give it.
type paints struct{ gitless }

func (paints) NewLarge(context.Context, lanes.Project, string, string) ([]lanes.LargeFile, error) {
	return []lanes.LargeFile{{Path: "crane.png", SHA256: "abcdef", Size: 7}}, nil
}
func (paints) KeepLarge(_ context.Context, _ lanes.Project, _ []lanes.LargeFile, archive io.Reader) error {
	_, err := io.Copy(io.Discard, archive)
	return err
}

type keptIn struct{ *room }

func (keptIn) TakeLarge(context.Context, string, []lanes.LargeFile, io.Writer) error {
	return errors.New("no more room")
}

// Work without its large files is not all there, so it stays in its sandbox as other work that is not saved.
func TestWorkIsNotSavedWithoutItsLargeFiles(t *testing.T) {
	r := &room{there: true, told: make(chan struct{})}
	kept := &memory{worker: lanes.Worker{ID: "1", State: lanes.Working}}
	if _, err := usecases.NewRunWorkerUseCase(kept, always{}, &bells{}, paints{}, keptIn{r}, noDesk{}, lanes.Agents{agent{room: r}}).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if w := kept.worker; w.State != lanes.Failed || w.Made != "" || w.Sandbox == "" || w.Trouble.Text != "no more room" {
		t.Errorf("it is %+v", w)
	}
}
