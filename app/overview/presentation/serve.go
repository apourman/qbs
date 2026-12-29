// Package presentation serves the Overview page: every project's work and notes in one local web
// page.
package presentation

import (
	"context"
	"errors"
	"net"
	"net/http"

	web "github.com/apourman/qbs/app/shared/presentation"
	overview "github.com/apourman/qbs/core/overview/domain"
)

// ShowVersion says which qbs runs, and which one waits for it to start again.
type ShowVersion interface {
	Execute(running overview.Running) overview.Version
}

// App is the page of the projects in a folder.
type App struct {
	// Open wires the page to the projects in folder.
	Open        func(folder string) Page
	ShowVersion ShowVersion
}

// versionsView has each part of qbs that has a version of its own.
type versionsView struct {
	App appVersionView `json:"app"`
}

type appVersionView struct {
	Version  string `json:"version"`
	Released bool   `json:"released"`
	// Installed waits for this qbs to start again, or is "".
	Installed  string `json:"installed"`
	InTerminal bool   `json:"inTerminal"`
}

// Serve answers as running, with the page of its folder, on listeners, which are at port,
// until it is told to stop, which a newer qbs does. Only browsers with an address signed
// with key get in.
func (a App) Serve(listeners []net.Listener, port string, key overview.Key, running overview.Running) error {
	stop := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.Handle("/", Handler(a.Open(running.Folder)))
	mux.HandleFunc("GET /api/app", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, map[string]any{"folder": running.Folder, "started": running.Started})
	})
	mux.HandleFunc("GET /api/versions", func(w http.ResponseWriter, _ *http.Request) {
		app := a.ShowVersion.Execute(running)
		web.Send(w, http.StatusOK, versionsView{App: appVersionView{app.Running, app.Released, app.Installed, running.InTerminal}})
	})
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, map[string]any{})
		select {
		case stop <- struct{}{}:
		default: // it is stopping
		}
	})
	guard := newGuard(key, port, running.Started, mux)
	server := http.Server{Handler: web.LocalOnly(guard)}
	done := make(chan error, 1)
	go func() {
		<-stop
		// It finishes what it was asked before, such as making a project.
		done <- server.Shutdown(context.Background())
	}()
	failed := make(chan error, len(listeners))
	for _, listener := range listeners {
		go func() { failed <- server.Serve(listener) }()
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-done
}
