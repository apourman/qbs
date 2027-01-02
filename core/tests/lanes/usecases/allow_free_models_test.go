package usecases_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	"github.com/apourman/qbs/core/lanes/usecases"
)

func TestTheModelSaysWhoWorksAndAFreeOneHasToBeAllowed(t *testing.T) {
	kept := &known{shelf: &shelf{}}
	start := func(model string) usecases.StartWorkerResult {
		t.Helper()
		started, err := usecases.NewStartWorkerUseCase(kept, &crew{}, three, nil).Execute(usecases.StartWorkerInput{Project: harbor, Title: "A crane", Model: model})
		if err != nil {
			t.Fatal(err)
		}
		return started
	}
	for model, who := range map[string]string{"": "Claude", "opus": "Claude", "gpt": "Codex", "gemini": "", "hy": ""} {
		if started := start(model); started.Worker.Agent != who || (started.Refusal == "") != (who != "") {
			t.Errorf("with the model %q: %+v", model, started)
		}
	}
	kept.free = true
	if started := start("hy"); started.Worker.Agent != "OpenCode" {
		t.Errorf("once it is allowed: %+v", started)
	}
}

// ends notes whom it ends. The first one ends only once the others were told to.
type ends struct {
	lanes.Shift
	mu    sync.Mutex
	ended []string
	all   sync.WaitGroup
}

// On says that all of them are at work here.
func (e *ends) On(lanes.Project, string) bool { return true }

func (e *ends) End(_ lanes.Project, id string) {
	e.mu.Lock()
	e.ended = append(e.ended, id)
	e.mu.Unlock()
	e.all.Done()
	e.all.Wait()
}

func TestFreeWorkersAllEndAtOnceWhenTheUserTurnsThemOff(t *testing.T) {
	kept := &known{shelf: &shelf{workers: []lanes.Worker{{ID: "1", Agent: "Claude"}, {ID: "2", Agent: "OpenCode"}, {ID: "3", Agent: "Gone"}, {ID: "4", Agent: "OpenCode", Model: "not there any more"}}}, free: true}
	shift := &ends{}
	shift.all.Add(2)
	allow := usecases.NewAllowFreeModelsUseCase(kept, shift, three)
	for _, on := range []bool{true, false} {
		if err := allow.Execute(usecases.AllowFreeModelsInput{Project: harbor, Allow: on}); err != nil || kept.free != on {
			t.Fatalf("allowed: %v, %v", kept.free, err)
		}
	}
	slices.Sort(shift.ended)
	if !slices.Equal(shift.ended, []string{"2", "4"}) {
		t.Errorf("it ended %v", shift.ended)
	}
}

func TestAFreeWorkerDoesNotBeginOnceTheyAreOff(t *testing.T) {
	kept := &known{shelf: &shelf{workers: []lanes.Worker{{ID: "1", Agent: "OpenCode", Model: "hy", State: lanes.Working}}}}
	if _, err := usecases.NewRunWorkerUseCase(kept, always{}, &bells{}, gitless{}, &room{}, noDesk{}, three).Execute(usecases.RunWorkerInput{Project: harbor, ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if worker := kept.workers[0]; worker.State != lanes.Failed || !strings.Contains(worker.Trouble.Text, "Free models are off for this project") {
		t.Errorf("it is %+v", worker)
	}
}
