//go:build windows

// Package presentation is the window that shows the page of qbs.
package presentation

import (
	"encoding/base64"
	"html"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"

	"github.com/apourman/qbs/app/windows/page/domain"
	"github.com/apourman/qbs/app/windows/page/usecases"
)

const title = "qbs"

// OpenPage finds what to show.
type OpenPage interface {
	Execute(usecases.OpenPageInput) domain.Page
}

// Window shows the page in a window of app.
type Window struct {
	app      *application.App
	openPage OpenPage
	later    <-chan string
}

// NewWindow shows in app what openPage finds. It asks again at each later start, which later
// gives as the path of qbs that start has.
func NewWindow(app *application.App, openPage OpenPage, later <-chan string) *Window {
	return &Window{app: app, openPage: openPage, later: later}
}

// Show opens the window, and in it the page at place, or why there is none.
func (w *Window) Show(place domain.Place) *application.WebviewWindow {
	background := application.NewRGB(255, 255, 255) // that of qbs's page, which takes its place
	// Not w.app.Env.IsDarkMode, which says no until the app runs.
	if w32.IsCurrentlyDarkMode() {
		background = application.NewRGB(20, 23, 27)
	}
	window := w.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: title, Width: 1280, Height: 860,
		HTML: saying(""), BackgroundColour: background,
		ZoomControlEnabled: true,
		// Wails allows everything when none is named. The rest is asked for, as in a browser.
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionCamera:      application.PermissionDeny,
			application.PermissionMicrophone:  application.PermissionDeny,
			application.PermissionGeolocation: application.PermissionDeny,
		},
	})
	ready := make(chan struct{})
	once := sync.OnceFunc(func() { close(ready) })
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) { once() })
	go w.follow(window, place, ready)
	return window
}

// patience is how long a start may go without an answer before a later one asks anew.
const patience = 30 * time.Second

// follow shows what each start asks for.
func (w *Window) follow(window *application.WebviewWindow, place domain.Place, ready <-chan struct{}) {
	var opened loads
	for shown := ""; ; place.Program = <-w.later {
		if opened.failed.Load() {
			shown = "" // the page did not load, so it is opened again
		}
		page := w.ask(window, &place, shown, ready)
		shown = page.Started
		switch {
		case page.Says != "":
			say(window, page.Says)
		case page.Address != "":
			allowBrowserKeys(window)
			opened.open(window, page.Address)
		}
	}
}

// ask returns what to show. It asks one question at a time until one has gone unanswered for
// patience. A later start then asks anew: what was asked before is left running, and its
// answer is never read.
func (w *Window) ask(window *application.WebviewWindow, place *domain.Place, shown string, ready <-chan struct{}) domain.Page {
	wait := func(text string) {
		if shown == "" { // a page that is shown stays
			say(window, text)
		}
	}
	for {
		answered := make(chan domain.Page, 1)
		go func(in usecases.OpenPageInput) { answered <- w.openPage.Execute(in) }(usecases.OpenPageInput{Place: *place, Shown: shown})
		<-ready
		soon, late := time.After(3*time.Second), time.After(patience)
		var later <-chan string // heard only once this question is late
		for again := false; !again; {
			select {
			case page := <-answered:
				return page
			case <-soon:
				wait("Waiting for qbs in " + place.Distribution + "…")
			case <-late:
				later = w.later
				wait("Still waiting for qbs in " + place.Distribution + ". Click the qbs icon again to try anew.")
			case place.Program = <-later:
				again = true
			}
		}
	}
}

// say puts a sentence in place of the page. Wails's SetHTML would leave the scripts of the
// page it replaces running.
func say(window *application.WebviewWindow, text string) {
	window.SetURL("data:text/html;charset=utf-8;base64," + base64.StdEncoding.EncodeToString([]byte(saying(text))))
}

// saying is a page of the window's own.
func saying(text string) string {
	return `<meta charset="utf-8"><title>` + title + `</title><meta name="color-scheme" content="light dark">` +
		`<p style="font:16px 'Segoe UI', sans-serif; margin:40px; white-space:pre-wrap; overflow-wrap:anywhere">` + html.EscapeString(text)
}
