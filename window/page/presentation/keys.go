//go:build windows

package presentation

import (
	"reflect"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// allowBrowserKeys gives the pages opened from now on the browser's own keys, such as
// Ctrl+F to find and Ctrl and + to zoom. Wails turns them off and has no option for it.
//
// ponytail: it reaches into Wails's own fields, which is safe only because go.mod names one
// exact version and the window's test presses such a key. Use the option once Wails has one.
func allowBrowserKeys(window *application.WebviewWindow) {
	application.InvokeSync(func() {
		impl := reflect.ValueOf(window).Elem().FieldByName("impl").Elem().Elem()
		field := impl.FieldByName("chromium")
		chromium := reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
		settings := chromium.MethodByName("GetSettings").Call(nil)[0]
		settings.MethodByName("PutAreBrowserAcceleratorKeysEnabled").Call([]reflect.Value{reflect.ValueOf(true)})
	})
}
