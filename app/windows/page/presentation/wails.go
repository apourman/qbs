//go:build windows

package presentation

import (
	"reflect"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// loads tells whether the address opened last failed to load. Wails says that a load ended,
// and keeps to itself how.
//
// ponytail: safe only because go.mod names one exact version and the window's test fails a
// load. Use Wails's event once it says whether the load succeeded.
type loads struct {
	watched any         // the web view that is heard
	loaded  bool        // the address has loaded; only the main thread reads or writes it
	failed  atomic.Bool // a load failed, and none has succeeded since the address was opened
}

// open opens address, and notes from then on how it loads. A load that succeeded stands:
// one that fails after it, such as a link that the window refused, leaves the page as it was.
func (l *loads) open(window *application.WebviewWindow, address string) {
	application.InvokeSync(func() {
		l.loaded = false
		l.failed.Store(false)
		view := chromium(window)
		if view.Interface() == l.watched { // Wails makes a new web view when one breaks down
			return
		}
		field := view.Elem().FieldByName("NavigationCompletedCallback")
		wails := reflect.ValueOf(field.Interface()) // what it held, to call still
		field.Set(reflect.MakeFunc(field.Type(), func(args []reflect.Value) []reflect.Value {
			// A sentence of the window's own may end its load only after the address was opened.
			if strings.HasPrefix(args[0].MethodByName("GetSource").Call(nil)[0].String(), "http") {
				if args[1].MethodByName("GetIsSuccess").Call(nil)[0].Bool() {
					l.loaded = true
					l.failed.Store(false)
				} else if !l.loaded {
					l.failed.Store(true)
				}
			}
			return wails.Call(args)
		}))
		l.watched = view.Interface()
	})
	window.SetURL(address)
}

// chromium returns the web view of window, which Wails keeps to itself. It is called on the
// main thread.
func chromium(window *application.WebviewWindow) reflect.Value {
	field := reflect.ValueOf(window).Elem().FieldByName("impl").Elem().Elem().FieldByName("chromium")
	return reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
}
