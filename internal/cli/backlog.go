package cli

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/apourman/qbs/internal/adapters/in/backlogweb"
	"github.com/apourman/qbs/internal/adapters/out/backlogfiles"
	"github.com/apourman/qbs/internal/adapters/out/git"
	app "github.com/apourman/qbs/internal/app/backlog"
	"github.com/apourman/qbs/internal/domain/backlog"
)

const defaultBacklogPort = 4317

// serveBacklog serves the primary checkout's .backlog.
func serveBacklog(dir string, port int, stdout io.Writer) error {
	root, items, err := backlogItems(dir)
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
	service := app.Service{Store: backlogfiles.Store{Dir: items}}
	assets := os.DirFS(filepath.Join(items, "assets"))
	specs := os.DirFS(filepath.Join(root, ".specs"))
	return http.Serve(listener, backlogweb.Handler(filepath.Base(root), service, assets, specs))
}

// newBacklogItem creates an item stub with the next free number and prints
// its path, so agents claim numbers without racing each other.
func newBacklogItem(dir, title string, stdout io.Writer) error {
	_, items, err := backlogItems(dir)
	if err != nil {
		return err
	}
	item, err := app.Service{Store: backlogfiles.Store{Dir: items}}.Create(backlog.Item{"title": title})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, filepath.Join(items, item["id"]+".md"))
	return err
}

// backlogItems returns the primary checkout's root and its .backlog/items, so
// linked worktrees share one backlog with it.
func backlogItems(dir string) (root, items string, err error) {
	repo, err := git.Detect(dir)
	if err != nil {
		return "", "", err
	}
	root = repo.Root
	if filepath.Base(repo.CommonDir) == ".git" {
		root = filepath.Dir(repo.CommonDir)
	}
	if info, err := os.Stat(filepath.Join(root, ".backlog")); err != nil || !info.IsDir() {
		return "", "", fmt.Errorf("no backlog in %s; run qbs init first", root)
	}
	items = filepath.Join(root, ".backlog", "items")
	return root, items, os.MkdirAll(items, 0o755)
}
