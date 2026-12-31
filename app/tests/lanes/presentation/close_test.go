package presentation_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/apourman/qbs/app/lanes/presentation"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	"github.com/apourman/qbs/tools/testkit/machine"
)

type (
	slowTidy  struct{ done chan struct{} }
	nothing   struct{}
	noWorker  struct{}
	noServing struct{}
)

func (s slowTidy) Execute(context.Context, string) error { <-s.done; return nil }
func (nothing) Execute()                                 {}

func (noWorker) Execute(workers.StopWorkerInput) (*lanes.WorkerEnded, error) { return nil, nil }
func (noServing) Execute(workers.StopServingInput) error                     { return nil }

// On Windows the older qbs stays as a process beside the newer one, which would save what a
// killed qbs left while the older one still does.
func TestCloseWaitsForTheLookAfterAnEarlierQbs(t *testing.T) {
	tidy := slowTidy{make(chan struct{})}
	page := presentation.Lanes{TidyLanes: tidy, Tidying: &sync.WaitGroup{}, AnnounceClosing: nothing{}, CloseChats: nothing{}, StopWorker: noWorker{}, StopServing: noServing{}}
	page.Open()
	closed := make(chan struct{})
	go func() { defer close(closed); page.Close() }()
	select {
	case <-closed:
		t.Fatal("it closed while it still saves")
	case <-time.After(100 * time.Millisecond):
	}
	close(tidy.done)
	select {
	case <-closed:
	case <-time.After(machine.Patience):
		t.Fatal("it does not close")
	}
}
