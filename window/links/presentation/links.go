//go:build windows

// Package presentation keeps the window on qbs, and hands the links that lead elsewhere
// to the user's browser.
package presentation

import (
	"crypto/rand"
	_ "embed"
	"log"
	"net/http"
	"reflect"
	"strings"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/apourman/qbs/window/links/domain"
	"github.com/apourman/qbs/window/links/usecases"
)

// OpenLink opens a link in the user's browser.
type OpenLink interface {
	Execute(usecases.OpenLinkInput) error
}

// Links watches where the page of a window leads.
type Links struct {
	openLink OpenLink
	word     string // which only script knows, and says before each link
}

func NewLinks(openLink OpenLink) *Links {
	return &Links{openLink: openLink, word: rand.Text() + " "}
}

//go:embed links.js
var script string

// Options adds what the links need to those of the app.
func (l *Links) Options(options application.Options) application.Options {
	options.RawMessageHandler = l.asked
	// Wails answers every page in the window at an address of its own, where a page could read
	// the clipboard or open anything. qbs's page needs none of it, so nothing answers there.
	options.Assets.Middleware = func(http.Handler) http.Handler { return http.NotFoundHandler() }
	return options
}

func (l *Links) asked(window application.Window, message string, from *application.OriginInfo) {
	link, known := strings.CutPrefix(message, l.word)
	shown, isPage := window.(*application.WebviewWindow)
	if !known || !isPage {
		return
	}
	var qbs domain.Qbs
	application.InvokeSync(func() { qbs = shownIn(shown) })
	if err := l.openLink.Execute(usecases.OpenLinkInput{Qbs: qbs, Page: from.Origin, Link: domain.Link(link)}); err != nil {
		log.Print(err)
	}
}

// Watch keeps window on the qbs whose address it was last given. It is called before the
// app runs.
func (l *Links) Watch(window *application.WebviewWindow) {
	var watched any
	// A hook runs before what else waits for this event, such as opening the page of qbs.
	// The first is for a page of the window's own. Wails makes a new web view when one
	// breaks down, which then has to be watched too.
	window.RegisterHook(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			view := inside(window, "chromium")
			if view.Interface() == watched {
				return
			}
			view.Elem().FieldByName("NavigationPolicy").Set(reflect.ValueOf(func(address string) bool { return shownIn(window).Keeps(address) }))
			code := []reflect.Value{reflect.ValueOf(strings.Replace(script, "WORD", l.word, 1))}
			view.MethodByName("Init").Call(code) // in every page from the next one on
			view.MethodByName("Eval").Call(code) // in this one
			watched = view.Interface()
		})
	})
}

// shownIn returns the qbs at the address that the program, and not a page, opened last.
func shownIn(window *application.WebviewWindow) domain.Qbs {
	return domain.Qbs{Address: inside(window, "lastNavigatedURL").String()}
}

// inside returns a field that Wails keeps to itself. It is called on the main thread.
//
// ponytail: safe only because go.mod names one exact version and the window's tests follow
// links. Use Wails's own way once it can refuse a page and run a script before each.
func inside(window *application.WebviewWindow, name string) reflect.Value {
	field := reflect.ValueOf(window).Elem().FieldByName("impl").Elem().Elem().FieldByName(name)
	return reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
}
