package usecases_test

import (
	"context"
	"errors"
	"slices"

	"github.com/apourman/qbs/core/sandboxes/domain"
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
func (c *computer) Prepare(_ context.Context, report func(int)) error {
	report(40)
	return c.step("prepare")
}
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
