// Package presentation serves the Overview page: every project's work and notes in one local web
// page.
package presentation

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
	selfupdate "github.com/apourman/qbs/core/selfupdate/domain"
	updates "github.com/apourman/qbs/core/selfupdate/usecases"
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

// ShowCheck says what the last check for updates found.
type ShowCheck interface{ Execute() updates.ShownCheck }

// CheckForUpdates asks GitHub for the latest release, and keeps the answer for ShowCheck.
type CheckForUpdates interface {
	Execute() (refusal string, err error)
}

// ShowUpdateWay says how the user updates the qbs that runs.
type ShowUpdateWay interface{ Execute() selfupdate.Way }

// App is the page of the projects in a folder.
type App struct {
	// Open wires the page to the projects in folder.
	Open        func(folder string) Page
	ShowVersion ShowVersion
	ShowWindow  ShowWindow
	// WindowWait is how long the page's versions wait for ShowWindow.
	WindowWait time.Duration
	// Synced compares each part that qbs sync installs. The page shows them as one.
	Synced          []ComparePart
	ShowCheck       ShowCheck
	CheckForUpdates CheckForUpdates
	ShowUpdateWay   ShowUpdateWay
	// UpdateEverything runs when the user presses Update.
	UpdateEverything UpdateEverything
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

// viewWindow is the row of the window that shown is.
func viewWindow(shown app.ShownWindow) *windowView {
	view := windowView{Installed: shown.Installed, Version: shown.Version}
	if shown.Behind {
		view.Command = "qbs update"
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

// skills is the row of the skills, or nil when a part cannot be read: no row,
// rather than a wrong one.
func (a App) skills() *skillsView {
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
	// qbs update would put a release in place of one that is updated by hand, or refuses.
	if view.Command != "" && a.ShowUpdateWay.Execute() == selfupdate.ByHand {
		view.Command = "qbs sync"
	}
	return &view
}

// checkView is the last check for updates.
type checkView struct {
	// At is null when the user never checked, and the rest then says nothing.
	At     *time.Time `json:"at"`
	Latest string     `json:"latest"`
	// Newer says that Latest can be installed over the qbs that runs.
	Newer bool     `json:"newer"`
	News  []string `json:"news"`
	// Page is where people read about Latest.
	Page string `json:"page"`
	// Command installs it where the button cannot, and is "" elsewhere.
	Command string `json:"command"`
}

func viewCheck(shown updates.ShownCheck, way selfupdate.Way) checkView {
	if shown.Latest == "" {
		return checkView{News: []string{}}
	}
	view := checkView{At: &shown.At, Latest: shown.Latest, Newer: shown.Newer, News: append([]string{}, shown.News...), Page: shown.Page()}
	if shown.Newer && way == selfupdate.WithSudo {
		view.Command = "sudo qbs update"
	}
	return view
}

// window is the row of the window, or nil when there is none, or Windows does not say in
// time what is installed: the running version is not held back for it, and a later look
// gets the row.
func (a App) window() *windowView {
	answered := make(chan *windowView, 1)
	go func() {
		// A window that Windows says nothing about gets no row, rather than a wrong one.
		if shown, err := a.ShowWindow.Execute(); err == nil && shown.Here {
			answered <- viewWindow(shown)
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
	page := a.Open(running.Folder)
	mux.Handle("/", Handler(page))
	mux.HandleFunc("GET /api/app", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, map[string]any{"folder": running.Folder, "started": running.Started})
	})
	mux.HandleFunc("GET /api/versions", func(w http.ResponseWriter, _ *http.Request) {
		qbs := a.ShowVersion.Execute(running)
		view := versionsView{Version: qbs.Running, Released: qbs.Released, Installed: qbs.Installed, InTerminal: running.InTerminal}
		view.Window = a.window()
		web.Send(w, http.StatusOK, view)
	})
	// It has an address of its own, so that no other part waits while it reads every skill.
	mux.HandleFunc("GET /api/skills", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, a.skills())
	})
	// Only the second asks GitHub, and only a click on the page asks for it.
	mux.HandleFunc("GET /api/update-check", func(w http.ResponseWriter, _ *http.Request) {
		web.Send(w, http.StatusOK, viewCheck(a.ShowCheck.Execute(), a.ShowUpdateWay.Execute()))
	})
	mux.HandleFunc("POST /api/update-check", change(&sync.Mutex{}, func(struct{}) (string, error) {
		return a.CheckForUpdates.Execute()
	}))
	update := updating{updateEverything: a.UpdateEverything, changing: page.Changing, now: updateView{Lines: []string{}}}
	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, _ *http.Request) {
		view := update.view()
		view.Button = a.ShowUpdateWay.Execute() == selfupdate.ByButton
		web.Send(w, http.StatusOK, view)
	})
	// It answers at once, since the update goes on when the page is closed.
	mux.HandleFunc("POST /api/update", change(&sync.Mutex{}, func(body struct{ Version string }) (string, error) {
		update.start(body.Version)
		return "", nil
	}))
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
		// It finishes what it was asked before, such as making a project or an update.
		err := server.Shutdown(context.Background())
		update.running.Wait()
		done <- err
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
