package data_test

import (
	"context"
	"errors"
	"testing"

	"github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// madeUp are sandboxes that take no memory.
type madeUp struct {
	shared.Sandboxes
	made []shared.MadeSandbox
}

func (m *madeUp) List(context.Context) ([]shared.MadeSandbox, error) { return m.made, nil }

func (m *madeUp) Start(_ context.Context, sandbox shared.Sandbox) error {
	m.made = append(m.made, shared.MadeSandbox{Name: sandbox.Name, Running: true, MemoryMB: sandbox.Size.Memory * 1024})
	return nil
}

func (m *madeUp) Resume(_ context.Context, name string) error {
	for i := range m.made {
		m.made[i].Running = m.made[i].Running || m.made[i].Name == name
	}
	return nil
}

func (m *madeUp) Resize(_ context.Context, name string, memoryGB, _ int) error {
	for i := range m.made {
		if m.made[i].Name == name {
			m.made[i].MemoryMB = memoryGB * 1024
		}
	}
	return nil
}

func TestCountedStartsAndGrowsOnlyWhatFits(t *testing.T) {
	ctx, there := t.Context(), &madeUp{made: []shared.MadeSandbox{{Name: "old", MemoryMB: 4096}}}
	sandboxes := &data.Counted{
		Sandboxes: there,
		Memory: func() (shared.ComputerMemory, error) {
			return shared.ComputerMemory{TotalMB: 14 * 1024, FreeMB: 14 * 1024}, nil
		},
		Size: func() (shared.SandboxSize, error) { return shared.UsualSandboxSize, nil },
	}
	full := func(err error) bool { _, is := errors.AsType[shared.NoRoom](err); return is }
	if err := sandboxes.Start(ctx, shared.Sandbox{Name: "one"}); err != nil || there.made[1].MemoryMB != 4096 {
		t.Fatalf("the first, with what the user chose: %v, %+v", err, there.made)
	}
	if err := sandboxes.Resize(ctx, "one", 8, 32); err != nil {
		t.Fatal("growing to 8 GB:", err)
	}
	if err := sandboxes.Start(ctx, shared.Sandbox{Name: "two"}); err != nil {
		t.Fatal("the second:", err)
	}
	if err := sandboxes.Start(ctx, shared.Sandbox{Name: "three"}); !full(err) {
		t.Error("a third was started:", err)
	}
	if err := sandboxes.Resize(ctx, "two", 8, 32); !full(err) {
		t.Error("the second grew:", err)
	}
	if err := sandboxes.Resume(ctx, "old"); !full(err) {
		t.Error("the stopped one went on:", err)
	}
	if err := sandboxes.Resize(ctx, "one", 4, 32); err != nil {
		t.Error("giving memory back:", err)
	}
	if err := sandboxes.Resume(ctx, "old"); err != nil {
		t.Error("the stopped one, once there is room:", err)
	}
	if err := sandboxes.Start(ctx, shared.Sandbox{Name: "Not a name"}); err == nil || full(err) {
		t.Error("a name that cannot be:", err)
	}
	if len(there.made) != 3 {
		t.Errorf("there are %+v", there.made)
	}
}
