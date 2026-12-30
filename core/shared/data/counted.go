package data

import (
	"context"
	"errors"
	"slices"
	"sync"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// Counted lets Sandboxes, whoever makes them, start and grow only what this computer has the
// memory for.
type Counted struct {
	shared.Sandboxes
	Memory func() (shared.ComputerMemory, error)
	// Size is what the user chose for sandboxes that ask for nothing else.
	Size func() (shared.SandboxSize, error)
	// Closed is what none of them gets.
	Closed Closed
	// ponytail: one qbs counts one start at a time. A command beside a running qbs app can
	// start one more than fits; a lock file would stop that, once a command starts any.
	turn sync.Mutex
}

// Start starts sandbox if there is room.
func (c *Counted) Start(ctx context.Context, sandbox shared.Sandbox) error {
	c.turn.Lock()
	defer c.turn.Unlock()
	if refusal := sandbox.Refusal(); refusal != "" {
		return errors.New(refusal)
	}
	var err error
	if sandbox.Folders, err = c.Closed.open(sandbox.Folders); err != nil {
		return err
	}
	if refusal := sandbox.Refusal(); refusal != "" { // of what a link led to
		return errors.New(refusal)
	}
	if sandbox.Size == (shared.SandboxSize{}) {
		if sandbox.Size, err = c.Size(); err != nil {
			return err
		}
	}
	made, err := c.List(ctx)
	if err != nil {
		return err
	}
	if err := c.room(sandbox.Size.Memory*1024, made); err != nil {
		return err
	}
	return c.Sandboxes.Start(ctx, sandbox)
}

// Resume starts one that was stopped if there is room.
func (c *Counted) Resume(ctx context.Context, name string) error {
	c.turn.Lock()
	defer c.turn.Unlock()
	made, sandbox, err := c.find(ctx, name)
	if err != nil {
		return err
	}
	if sandbox.Running {
		return nil
	}
	if err := c.room(sandbox.MemoryMB, made); err != nil {
		return err
	}
	return c.Sandboxes.Resume(ctx, name)
}

// Resize gives more memory only if there is room for the rest of it.
func (c *Counted) Resize(ctx context.Context, name string, memoryGB, diskGB int) error {
	c.turn.Lock()
	defer c.turn.Unlock()
	made, sandbox, err := c.find(ctx, name)
	if err != nil {
		return err
	}
	if more := memoryGB*1024 - sandbox.MemoryMB; more > 0 && sandbox.Running {
		if err := c.room(more, made); err != nil {
			return err
		}
	}
	return c.Sandboxes.Resize(ctx, name, memoryGB, diskGB)
}

func (c *Counted) find(ctx context.Context, name string) ([]shared.MadeSandbox, shared.MadeSandbox, error) {
	made, err := c.List(ctx)
	if err != nil {
		return nil, shared.MadeSandbox{}, err
	}
	at := slices.IndexFunc(made, func(s shared.MadeSandbox) bool { return s.Name == name })
	if at < 0 {
		return nil, shared.MadeSandbox{}, errors.New("there is no sandbox called " + name)
	}
	return made, made[at], nil
}

func (c *Counted) room(wantedMB int, made []shared.MadeSandbox) error {
	memory, err := c.Memory()
	if err != nil {
		return err
	}
	return memory.Room(wantedMB, made)
}
