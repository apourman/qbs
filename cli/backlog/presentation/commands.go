// Package presentation runs the qbs backlog commands. The board they open is in app/.
package presentation

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	backlog "github.com/apourman/qbs/core/backlog/domain"
	app "github.com/apourman/qbs/core/backlog/usecases"
)

// FindBacklog is the workspace feature's use case this command calls, wired by
// the composition root, so the backlog feature never imports it.
type FindBacklog interface {
	Execute(dir string) (root, items string, err error)
}

// CreateItem is the use case behind qbs backlog new.
type CreateItem interface {
	Execute(item backlog.Item) (app.CreateItemResult, error)
}

// The use cases behind qbs backlog write and add.
type (
	ListItems interface {
		Execute() ([]backlog.Item, error)
	}
	UpdateItem interface {
		Execute(in app.UpdateItemInput) (app.UpdateItemResult, error)
	}
	AddToItem interface {
		Execute(in app.AddToItemInput) (backlog.Refusal, error)
	}
)

// Writing holds them for one backlog.
type Writing struct {
	ListItems  ListItems
	UpdateItem UpdateItem
	AddToItem  AddToItem
}

// Commands runs qbs backlog against the backlog a worktree's checkouts share.
type Commands struct {
	// FindBacklog finds the primary checkout's backlog from a worktree.
	FindBacklog FindBacklog
	// CreateItem opens the use case for the items kept in dir.
	CreateItem func(dir string) CreateItem
	// Write opens those that change an item kept in dir, of the project at root.
	Write func(root, dir string) Writing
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
	if len(args) > 0 && (args[0] == "write" || args[0] == "add") {
		if len(args) != 3 {
			return fmt.Errorf("backlog %s needs the number of an item and a file with the text", args[0])
		}
		dir, err := cwd()
		if err != nil {
			return err
		}
		return c.write(dir, args[1], args[2], args[0] == "add", stdout)
	}
	if len(args) > 1 {
		return fmt.Errorf("backlog has no command %q, only new, write and add", args[0])
	}
	if len(args) == 1 {
		// It used to take a port.
		if _, err := strconv.Atoi(args[0]); err != nil {
			return fmt.Errorf("backlog has no command %q, only new, write and add", args[0])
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
	created, err := c.CreateItem(items).Execute(backlog.Item{"title": title})
	if err != nil {
		return err
	}
	if created.Refusal != "" {
		return errors.New(string(created.Refusal))
	}
	_, err = fmt.Fprintln(stdout, shared.Printable(filepath.Join(items, created.Item["id"]+".md")))
	return err
}

// write puts the text in file in the place of the item with that number, or at its end, and
// prints the item's path.
func (c Commands) write(dir, number, file string, atEnd bool, stdout io.Writer) error {
	text, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(text)) == "" {
		return fmt.Errorf("there is nothing in %s", file)
	}
	root, items, err := c.FindBacklog.Execute(dir)
	if err != nil {
		return err
	}
	writing := c.Write(root, items)
	list, err := writing.ListItems.Execute()
	item := backlog.Numbered(list, number)
	if item == nil {
		return cmp.Or(err, fmt.Errorf("the backlog has no item %q", number))
	}
	var refusal backlog.Refusal
	if atEnd {
		refusal, err = writing.AddToItem.Execute(app.AddToItemInput{ID: item["id"], Text: string(text)})
	} else {
		var updated app.UpdateItemResult
		updated, err = writing.UpdateItem.Execute(app.UpdateItemInput{ID: item["id"], Text: string(text)})
		refusal = updated.Refusal
	}
	if err != nil {
		return err
	}
	if refusal != "" {
		return errors.New(string(refusal))
	}
	_, err = fmt.Fprintln(stdout, shared.Printable(filepath.Join(items, item["id"]+".md")))
	return err
}
