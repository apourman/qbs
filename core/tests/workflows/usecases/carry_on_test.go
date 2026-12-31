package usecases_test

import (
	"slices"
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// interrupted is a lane with two interrupted workers and a chat, which notes what goes on.
type interrupted struct{ went []string }

func (i *interrupted) Execute(lanes.Project) (workers.CutOff, error) {
	return workers.CutOff{Workers: []string{"1", "2"}, Chat: true}, nil
}

type passes struct{ *interrupted }

func (p passes) Execute(in workers.TellWorkerInput) (workers.ToldWorker, error) {
	p.went = append(p.went, in.ID)
	return workers.ToldWorker{}, nil
}

type tries struct{ *interrupted }

func (t tries) Execute(lanes.Project) { t.went = append(t.went, "chat") }

func TestCarryingOnHasTheWorkersGoOnBeforeTheChat(t *testing.T) {
	for worker, goes := range map[string][]string{"": {"1", "2", "chat"}, "2": {"2"}} {
		lane := &interrupted{}
		carryOn := workflows.NewCarryOnUseCase(lane, passes{lane}, tries{lane})
		if refusal, err := carryOn.Execute(workflows.CarryOnInput{Worker: worker}); err != nil || refusal != "" || !slices.Equal(lane.went, goes) {
			t.Errorf("for %q went on %q, %q, %v", worker, lane.went, refusal, err)
		}
	}
}

type leaves []lanes.WorkerEnded

func (l leaves) Execute(lanes.Project) ([]lanes.WorkerEnded, error) { return l, nil }

func TestLeavingWhatMadeNothingOpensItsItem(t *testing.T) {
	item := &crane{backlog.Item{"id": "001-crane", "status": "doing"}}
	left := workflows.NewLeaveInterruptedUseCase(leaves{{Item: "001-crane"}}, listsCrane{item}, updatesCrane{item})
	if err := left.Execute(lanes.Project{}); err != nil || item.item["status"] != "open" {
		t.Errorf("the item is %v, %v", item.item, err)
	}
}
