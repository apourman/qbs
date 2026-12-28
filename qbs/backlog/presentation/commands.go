package presentation

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	app "github.com/apourman/qbs/qbs/backlog/usecases"
)

const defaultPort = 4317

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
		return errors.New("backlog accepts an optional port")
	}
	port := defaultPort
	if len(args) == 1 {
		p, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("invalid backlog port %q", args[0])
		}
		port = p
	}
	dir, err := cwd()
	if err != nil {
		return err
	}
	return c.serve(dir, port, stdout)
}

// serve serves the primary checkout's .backlog.
func (c Commands) serve(dir string, port int, stdout io.Writer) error {
	root, items, err := c.FindBacklog.Execute(dir)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "Backlog: http://localhost:%d (%s)\n", port, items); err != nil {
		return err
	}
	service := app.Service{Store: c.Store(items)}
	assets := os.DirFS(filepath.Join(items, "assets"))
	specs := os.DirFS(filepath.Join(root, ".specs"))
	return http.Serve(listener, Handler(filepath.Base(root), "/", "/", service, assets, specs))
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
