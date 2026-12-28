package presentation

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	app "github.com/apourman/qbs/qbs/backlog/usecases"
)

// FindBacklog is the workspace feature's use case this command calls, wired by
// the composition root, so the backlog feature never imports it.
type FindBacklog interface {
	Execute(dir string) (root, items string, err error)
}

// Commands runs qbs backlog against the backlog a worktree's checkouts share.
type Commands struct {
	// FindBacklog finds the primary checkout's backlog from a worktree.
	FindBacklog FindBacklog
	// Store opens the backlog items kept in dir.
	Store func(dir string) backlog.Store
	// OpenBoard shows the board of the project at root, which qbs app does.
	OpenBoard func(root string, stdout io.Writer) error
}

// Run runs qbs backlog args from the directory cwd returns, reading it only
// once the args are valid.
func (c Commands) Run(args []string, cwd func() (string, error), stdout io.Writer) error {
	if len(args) > 0 && args[0] == "new" {
		if len(args) != 2 || strings.HasPrefix(args[1], "-") {
			return errors.New("backlog new needs one quoted title")
		}
		dir, err := cwd()
		if err != nil {
			return err
		}
		return c.newItem(dir, args[1], stdout)
	}
	if len(args) > 1 {
		return errors.New("backlog takes nothing but new and a quoted title")
	}
	if len(args) == 1 {
		// It used to take a port.
		if _, err := strconv.Atoi(args[0]); err != nil {
			return fmt.Errorf("backlog has no command %q, only new", args[0])
		}
		if _, err := fmt.Fprintln(stdout, "Ports are no longer used; opening the board."); err != nil {
			return err
		}
	}
	dir, err := cwd()
	if err != nil {
		return err
	}
	root, _, err := c.FindBacklog.Execute(dir)
	if err != nil {
		return err
	}
	return c.OpenBoard(root, stdout)
}

// newItem creates an item stub with the next free number and prints its
// path, so agents claim numbers without racing each other.
func (c Commands) newItem(dir, title string, stdout io.Writer) error {
	_, items, err := c.FindBacklog.Execute(dir)
	if err != nil {
		return err
	}
	item, err := app.Service{Store: c.Store(items)}.Create(backlog.Item{"title": title})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, filepath.Join(items, item["id"]+".md"))
	return err
}
