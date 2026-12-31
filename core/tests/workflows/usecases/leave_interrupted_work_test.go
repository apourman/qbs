package usecases_test

import (
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	lanes "github.com/apourman/qbs/core/lanes/domain"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

type leaves []lanes.WorkerEnded

func (l leaves) Execute(lanes.Project) ([]lanes.WorkerEnded, error) { return l, nil }

func TestLeavingWhatMadeNothingOpensItsItem(t *testing.T) {
	item := &crane{backlog.Item{"id": "001-crane", "status": "doing"}}
	left := workflows.NewLeaveInterruptedWorkUseCase(leaves{{Item: "001-crane"}}, listsCrane{item}, updatesCrane{item})
	if err := left.Execute(lanes.Project{}); err != nil || item.item["status"] != "open" {
		t.Errorf("the item is %v, %v", item.item, err)
	}
}
