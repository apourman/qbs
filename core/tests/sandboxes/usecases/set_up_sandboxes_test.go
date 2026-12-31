package usecases_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/sandboxes/domain"
	"github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestSettingUp(t *testing.T) {
	for name, c := range map[string]struct {
		computer *computer
		did      string
		refusal  string
		err      string
	}{
		"in order":                       {&computer{mb: 16384}, "fetch prepare try", "", ""},
		"nothing without KVM":            {&computer{mb: 16384, lack: domain.NoRight}, "", "You may not use KVM yet", ""},
		"nothing without memory":         {&computer{mb: 8192, made: []shared.MadeSandbox{{Running: true, MemoryMB: 6000}}}, "", "There is no room for 2 GB", ""},
		"not past a download that fails": {&computer{mb: 16384, fails: "fetch"}, "fetch", "", "the download did not work: it broke"},
		"not past an image that fails":   {&computer{mb: 16384, fails: "prepare"}, "fetch prepare", "", "the starting image could not be prepared: it broke"},
	} {
		var said []string
		refusal, err := usecases.NewSetUpSandboxesUseCase(c.computer, c.computer, c.computer).Execute(t.Context(), usecases.SetUpSandboxesInput{Report: func(doing string) { said = append(said, doing) }})
		if did := strings.Join(c.computer.did, " "); did != c.did {
			t.Errorf("%s: it did %q", name, did)
		}
		if (refusal == "") != (c.refusal == "") || !strings.Contains(refusal, c.refusal) || c.err == "" && err != nil || c.err != "" && (err == nil || err.Error() != c.err) {
			t.Errorf("%s: %q, %v", name, refusal, err)
		}
		if c.did != "" && !slices.Contains(said, "Step 1 of 3: downloading what runs sandboxes, 50%") {
			t.Errorf("%s: the download was not followed: %q", name, said)
		}
		if strings.Contains(c.did, "prepare") && !slices.Contains(said, "Step 2 of 3: preparing the starting image. This takes a few minutes, 40%") {
			t.Errorf("%s: preparing was not followed: %q", name, said)
		}
	}
}
