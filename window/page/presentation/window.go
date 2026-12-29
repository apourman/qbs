//go:build windows

// Package presentation is the window that shows the page of qbs.
package presentation

import (
	"html"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"

	"github.com/apourman/qbs/window/page/domain"
)

const title = "qbs"

// OpenPage finds the address to show.
type OpenPage interface {
	Execute(domain.Place) (string, error)
}

// Window shows the page in a window of app.
type Window struct {
	app      *application.App
	openPage OpenPage
}

func NewWindow(app *application.App, openPage OpenPage) *Window {
	return &Window{app: app, openPage: openPage}
}

// Show opens the window, and the page at place in it once qbs has given its address.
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
	go func() {
		address, err := w.openPage.Execute(place)
		<-ready
		if err != nil {
			window.SetHTML(saying(err.Error()))
			return
		}
		allowBrowserKeys(window)
		window.SetURL(address)
	}()
	return window
}

// saying is a page of the window's own.
func saying(text string) string {
	return `<title>` + title + `</title><meta name="color-scheme" content="light dark"><p style="font:16px 'Segoe UI', sans-serif; margin:40px">` + html.EscapeString(text)
}
