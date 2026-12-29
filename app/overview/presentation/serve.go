// Package presentation serves the Overview page: every project's work and notes in one local web
// page.
package presentation

import (
	"context"
	"errors"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// ShowVersion says which qbs runs, and which one waits for it to start again.
type ShowVersion interface {
	Execute(running overview.Running) overview.Version
}

// ShowWindow says which of qbs's own windows is installed, and whether it is older.
type ShowWindow interface {
	Execute() (app.ShownWindow, error)
}

// ComparePart compares something that qbs installs beside itself with what this qbs ships.
type ComparePart interface {
	Execute() (shared.Part, error)
}

// App is the page of the projects in a folder.
type App struct {
	// Open wires the page to the projects in folder.
	Open        func(folder string) Page
	ShowVersion ShowVersion
	ShowWindow  ShowWindow
	// WindowWait is how long the page's versions wait for ShowWindow.
	WindowWait time.Duration
	// Synced compares each part that qbs sync installs. The page shows them as one.
	Synced []ComparePart
}

// versionsView is which qbs runs, which one waits for it to start again, and each part
// that has a version of its own.
type versionsView struct {
	Version  string `json:"version"`
	Released bool   `json:"released"`
	// Installed waits for this qbs to start again, or is "".
	Installed  string `json:"installed"`
	InTerminal bool   `json:"inTerminal"`
	// Window is null where there is no Windows window, or nothing is known of it yet.
	Window *windowView `json:"window"`
}

type windowView struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	// Command brings an older window up to date, and is "" while it is not older.
	Command string `json:"command"`
}

// viewWindow is the window beside the app of folder.
func viewWindow(shown app.ShownWindow, folder string) *windowView {
	view := windowView{Installed: shown.Installed, Version: shown.Version}
	if shown.Behind {
		// In single quotes a shell takes every character as it is, but for that quote.
		view.Command = "qbs app --icon '" + strings.ReplaceAll(folder, "'", `'\''`) + "'"
	}
	return &view
}

// skillsView stands for everything that qbs sync installs.
type skillsView struct {
	Installed bool `json:"installed"`
	// Changed names the skills that the user changed.
	Changed []string `json:"changed"`
	// Command brings what is older up to date, and is "" while nothing is.
	Command string `json:"command"`
}

// skills is the row of the skills beside running, or nil when a part cannot be read: no row,
// rather than a wrong one.
func (a App) skills(running overview.Running) *skillsView {
	view := skillsView{Changed: []string{}}
	for _, compare := range a.Synced {
		part, err := compare.Execute()
		if err != nil {
			return nil
		}
		view.Installed = view.Installed || part.Installed
		view.Changed = append(view.Changed, part.Changed...)
		if part.Behind {
			view.Command = "qbs update"
		}
	}
	// qbs update would put a release in place of a qbs built from source, and refuses on
	// Windows.
	if view.Command != "" && (!a.ShowVersion.Execute(running).Released || selfupdate.Platform{OS: runtime.GOOS}.CheckSupported() != nil) {
		view.Command = "qbs sync"
	}
	return &view
}

// window is the row of the window, or nil when there is none, or Windows does not say in
// time what is installed: the running version is not held back for it, and a later look
// gets the row.
func (a App) window(folder string) *windowView {
	answered := make(chan *windowView, 1)
	go func() {
		// A window that Windows says nothing about gets no row, rather than a wrong one.
		if shown, err := a.ShowWindow.Execute(); err == nil && shown.Here {
			answered <- viewWindow(shown, folder)
			return
		}
		answered <- nil
	}()
	select {
	case row := <-answered:
		return row
	case <-time.After(a.WindowWait):
		return nil
	}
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
		qbs := a.ShowVersion.Execute(running)
		view := versionsView{Version: qbs.Running, Released: qbs.Released, Installed: qbs.Installed, InTerminal: running.InTerminal}
		view.Window = a.window(running.Folder)
		web.Send(w, http.StatusOK, view)
	})
	// It has an address of its own, so that no other part waits while it reads every skill.
	mux.HandleFunc("GET /api/skills", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, a.skills(running))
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
