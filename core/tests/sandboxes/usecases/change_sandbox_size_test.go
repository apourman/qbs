package usecases_test

import (
	"testing"

	"github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestChangingWhatASandboxGets(t *testing.T) {
	c := &computer{mb: 16384, size: shared.UsualSandboxSize}
	change := usecases.NewChangeSandboxSizeUseCase(c, c)
	if refusal, err := change.Execute(shared.SandboxSize{Memory: 40, MostMemory: 40, Disk: 32}); refusal == "" || err != nil || c.size != shared.UsualSandboxSize {
		t.Errorf("more than there is: %q, %v, %+v", refusal, err, c.size)
	}
	want := shared.SandboxSize{Memory: 2, MostMemory: 6, Disk: 16}
	if refusal, err := change.Execute(want); refusal != "" || err != nil || c.size != want {
		t.Errorf("%q, %v, %+v", refusal, err, c.size)
	}
}
