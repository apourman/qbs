package usecases_test

import (
	"testing"

	"github.com/apourman/qbs/core/sandboxes/domain"
	"github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestShowingSandboxes(t *testing.T) {
	c := &computer{ready: domain.Older, size: shared.UsualSandboxSize, made: []shared.MadeSandbox{{Name: "a", Running: true, MemoryMB: 4096}, {Name: "b", MemoryMB: 4096}}}
	shown, err := usecases.NewShowSandboxesUseCase(c, c, c).Execute(t.Context())
	if err != nil || shown.Kept != 2 || len(shown.Running) != 1 || shown.Running[0].Name != "a" || shown.RunningMB != 4096 || shown.Ready != domain.Older || shown.Disk != 7<<30 || shown.Size != shared.UsualSandboxSize || shown.Help.What != "" {
		t.Errorf("%+v, %v", shown, err)
	}
	if err := usecases.NewRemoveSandboxesUseCase(c).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if shown, err := usecases.NewShowSandboxesUseCase(c, c, c).Execute(t.Context()); err != nil || shown.Kept != 0 || shown.Ready != domain.No {
		t.Errorf("after removing: %+v, %v", shown, err)
	}
}
