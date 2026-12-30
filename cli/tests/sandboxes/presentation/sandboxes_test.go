package presentation_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/apourman/qbs/cli/sandboxes/presentation"
	"github.com/apourman/qbs/core/sandboxes/domain"
	"github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

type show usecases.ShownSandboxes

func (s show) Execute(context.Context) (usecases.ShownSandboxes, error) {
	return usecases.ShownSandboxes(s), nil
}

type setUp struct{ refusal string }

func (s setUp) Execute(_ context.Context, input usecases.SetUpSandboxesInput) (string, error) {
	for _, doing := range []string{"Step 1 of 3: downloading, 1%", "Step 1 of 3: downloading, 2%", "Step 2 of 3: preparing"} {
		input.Report(doing)
	}
	return s.refusal, nil
}

type remove struct{ times int }

func (r *remove) Execute(context.Context) error { r.times++; return nil }

func TestSandboxes(t *testing.T) {
	ready := show{Ready: domain.Older, Kept: 3, Running: []shared.MadeSandbox{{MemoryMB: 4096}, {MemoryMB: 2048}}, RunningMB: 6144, Disk: 5 << 29, Size: shared.UsualSandboxSize}
	blocked := show{Help: domain.NoRight.Help()}
	for name, c := range map[string]struct {
		args, answer string
		show         show
		refusal      string
		says         []string
		err          string
		removed      int
	}{
		"not ready":           {"", "", show{}, "", []string{"qbs sandboxes setup"}, "", 0},
		"a setup broken off":  {"", "", show{Disk: 3 << 29}, "", []string{"not ready", "takes 1.5 GB"}, "", 0},
		"it cannot any more":  {"", "", show{Help: blocked.Help, Disk: 3 << 29}, "", []string{"takes 1.5 GB"}, "You may not use KVM yet", 0},
		"ready":               {"", "", ready, "", []string{"take", "2.5 GB", "Running: 2 of 3, with 6.0 GB", "4 GB of memory, up to 8 GB", "32 GB of disk", "newer starting image"}, "", 0},
		"it cannot":           {"", "", blocked, "", []string{"1. Run this command", `sudo usermod -aG kvm "$USER"`}, "You may not use KVM yet", 0},
		"setting up":          {"setup", "", show{}, "", []string{"Step 1 of 3: downloading…\nStep 2 of 3: preparing…\nSandboxes are ready.\n"}, "", 0},
		"setting up fails":    {"setup", "", show{}, "There is no room", nil, "There is no room", 0},
		"it cannot be set up": {"setup", "", blocked, "", []string{"1. "}, "You may not use KVM yet", 0},
		"removing":            {"remove", "", show{}, "", []string{"removed"}, "", 1},
		"removing, a yes":     {"remove", "y\n", ready, "", []string{"every sandbox (3)", "removed"}, "", 1},
		"removing, a no":      {"remove", "\n", ready, "", nil, "nothing was removed", 0},
		"something else":      {"grow", "", ready, "", nil, "setup or remove", 0},
	} {
		var out bytes.Buffer
		removes := &remove{}
		var args []string
		if c.args != "" {
			args = []string{c.args}
		}
		err := presentation.Commands{ShowSandboxes: c.show, SetUpSandboxes: setUp{c.refusal}, RemoveSandboxes: removes}.Sandboxes(args, strings.NewReader(c.answer), &out)
		if (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: %v", name, err)
		}
		for _, says := range c.says {
			if !strings.Contains(out.String(), says) {
				t.Errorf("%s: no %q in %s", name, says, out.String())
			}
		}
		if removes.times != c.removed {
			t.Errorf("%s: removed %d times", name, removes.times)
		}
	}
}
