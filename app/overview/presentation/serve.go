// Package presentation serves the Overview page: every project's work and notes in one local web
// page.
package presentation

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	overview "github.com/apourman/qbs/core/overview/domain"
)

// App is the page of the projects in a folder.
type App struct {
	// Open wires the page to the projects in folder.
	Open func(folder string) Page
}

// Serve answers with the page of folder on listeners, which are at port, until it is told
// to stop, which a newer qbs does. Only browsers with an address signed with key get in.
func (a App) Serve(listeners []net.Listener, folder, port string, started time.Time, key overview.Key) error {
	stop := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.Handle("/", Handler(a.Open(folder)))
	mux.HandleFunc("GET /api/app", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, map[string]any{"folder": folder, "started": started})
	})
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, map[string]any{})
		select {
		case stop <- struct{}{}:
		default: // it is stopping
		}
	})
	guard := newGuard(key, port, started, mux)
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
