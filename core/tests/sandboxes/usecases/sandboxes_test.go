package usecases_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/sandboxes/domain"
	"github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// computer is one with sandboxes in memory. It fails at the step that fails names.
type computer struct {
	lack  domain.Lack
	ready domain.Ready
	fails string
	did   []string
	made  []shared.MadeSandbox
	size  shared.SandboxSize
	mb    int
}

func (c *computer) step(name string) error {
	c.did = append(c.did, name)
	if c.fails == name {
		return errors.New("it broke")
	}
	return nil
}

func (c *computer) Lacks() domain.Lack           { return c.lack }
func (c *computer) Ready() (domain.Ready, error) { return c.ready, nil }
func (c *computer) Fetch(_ context.Context, report func(int)) error {
	report(50)
	return c.step("fetch")
}
func (c *computer) Prepare(context.Context) error { return c.step("prepare") }
func (c *computer) Try(context.Context) error {
	err := c.step("try")
	if err == nil {
		c.ready = domain.Current
	}
	return err
}
func (c *computer) Remove(context.Context) error {
	c.ready, c.made = domain.No, nil
	return c.step("remove")
}
func (c *computer) Disk() (int64, error) { return 7 << 30, nil }
func (c *computer) List(context.Context) ([]shared.MadeSandbox, error) {
	return slices.Clone(c.made), nil
}
func (c *computer) Size() (shared.SandboxSize, error)  { return c.size, nil }
func (c *computer) Keep(size shared.SandboxSize) error { c.size = size; return nil }
func (c *computer) Memory() (shared.ComputerMemory, error) {
	return shared.ComputerMemory{TotalMB: c.mb, FreeMB: c.mb}, nil
}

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
	}
}

func TestShowingSandboxes(t *testing.T) {
	c := &computer{ready: domain.Older, size: shared.UsualSandboxSize, made: []shared.MadeSandbox{{Name: "a", Running: true, MemoryMB: 4096}, {Name: "b", MemoryMB: 4096}}}
	shown, err := usecases.NewShowSandboxesUseCase(c, c, c).Execute(t.Context())
	if err != nil || shown.Kept != 2 || len(shown.Running) != 1 || shown.Running[0].Name != "a" || shown.Ready != domain.Older || shown.Disk != 7<<30 || shown.Size != shared.UsualSandboxSize || shown.Help.What != "" {
		t.Errorf("%+v, %v", shown, err)
	}
	if err := usecases.NewRemoveSandboxesUseCase(c).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if shown, err := usecases.NewShowSandboxesUseCase(c, c, c).Execute(t.Context()); err != nil || shown.Kept != 0 || shown.Ready != domain.No {
		t.Errorf("after removing: %+v, %v", shown, err)
	}
}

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

func TestEachLackSaysWhatToDo(t *testing.T) {
	for lack, names := range map[domain.Lack]string{
		domain.NoHypervisor: "Windows Hypervisor Platform", domain.NoVirtualization: "BIOS or UEFI",
		domain.NoIntelKVM: "kvm_intel", domain.NoAMDKVM: "kvm_amd", domain.NoRight: "usermod -aG kvm",
	} {
		help := lack.Help()
		if all := help.What + help.Command + strings.Join(help.Steps, " "); help.What == "" || len(help.Steps) == 0 || !strings.Contains(all, names) {
			t.Errorf("%s: %+v", lack, help)
		}
	}
}
