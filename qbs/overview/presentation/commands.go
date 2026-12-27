// Package presentation serves the Overview page: every project's work and notes
// in one local web page.
package presentation

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
)

// address is where the page is served, unless something already uses it.
const address = "127.0.0.1:4318"

// Workspace is the workspace feature's use case this command calls.
type Workspace interface {
	Backlog(dir string) (root, items string, err error)
}

// OpenPage is the use case that opens the page in the browser.
type OpenPage interface{ Execute(url string) }

// Commands runs qbs app.
type Commands struct {
	// Workspace finds the primary checkout of the project a directory is in.
	Workspace Workspace
	// Open wires the page to the projects in folder.
	Open func(folder string) Page
	// OpenPage opens the page in the browser, or is nil to only print its address.
	OpenPage OpenPage
}

// Run runs qbs app args. Without a folder it shows the projects beside the one
// the directory cwd returns is in.
func (c Commands) Run(args []string, cwd func() (string, error), stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("app accepts an optional folder of projects")
	}
	dir, err := cwd()
	if err != nil {
		return err
	}
	folder := dir
	if len(args) == 1 {
		if folder = args[0]; !filepath.IsAbs(folder) {
			folder = filepath.Join(dir, folder)
		}
	} else if root, _, err := c.Workspace.Backlog(dir); err == nil {
		folder = filepath.Dir(root)
	}
	if info, err := os.Stat(folder); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", folder)
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		if listener, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return err
		}
	}
	url := fmt.Sprintf("http://localhost:%d/", listener.Addr().(*net.TCPAddr).Port)
	if _, err := fmt.Fprintf(stdout, "All projects in %s: %s\nPress Ctrl+C to stop.\n", folder, url); err != nil {
		return err
	}
	if c.OpenPage != nil {
		c.OpenPage.Execute(url)
	}
	return http.Serve(listener, Handler(c.Open(folder)))
}
