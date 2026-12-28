//go:build windows

package presentation

import (
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// OneWindow keeps every start with the same id to one window.
type OneWindow struct{ id string }

func NewOneWindow(id string) OneWindow { return OneWindow{id: id} }

// Options gives the window the class by which a later start finds it.
func (o OneWindow) Options(profile string) application.WindowsOptions {
	return application.WindowsOptions{WndClass: o.id, WebviewUserDataPath: profile}
}

// Claim reports whether this program is to show the window. When another one does, it
// brings that window to the front. It is called on the main thread, which then holds the
// claim until the program ends.
func (o OneWindow) Claim() bool {
	runtime.LockOSThread()
	name, titled := windows.StringToUTF16Ptr(o.id), windows.StringToUTF16Ptr(title)
	lock, _ := windows.CreateMutex(nil, false, name) // it reports one that exists as an error
	if lock == 0 {
		return true
	}
	// The other one may still be opening its window, or have closed it and be about to end.
	for until := time.Now().Add(10 * time.Second); time.Now().Before(until); {
		if state, _ := windows.WaitForSingleObject(lock, 20); state == windows.WAIT_OBJECT_0 || state == windows.WAIT_ABANDONED {
			return true
		}
		// By its title too, since Wails has a hidden window of the same class.
		if window := w32.FindWindowW(name, titled); window != 0 && w32.IsWindowVisible(window) && raise(window) {
			return false
		}
	}
	return false
}

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	isIconic          = user32.NewProc("IsIconic")
	attachThreadInput = user32.NewProc("AttachThreadInput")
)

// raise brings window to the front, and reports false when it closed meanwhile. Windows
// gives the right to come forward to the program that was clicked, which is this one, and
// may still refuse at first, or hand the front back to the Start menu. So this looks
// whether window stays in front, and tries again when it does not.
func raise(window w32.HWND) bool {
	var process uint32
	_, _ = windows.GetWindowThreadProcessId(windows.HWND(window), &process)
	w32.AllowSetForegroundWindow(process)
	// Only a minimised one is restored: that would shrink a maximised one.
	if minimised, _, _ := isIconic.Call(uintptr(window)); minimised != 0 {
		w32.ShowWindowAsync(window, w32.SW_RESTORE)
	}
	var since time.Time // when window came to the front
	for began := time.Now(); time.Since(began) < 1500*time.Millisecond; time.Sleep(20 * time.Millisecond) {
		front := w32.GetForegroundWindow()
		switch {
		case !windows.IsWindow(windows.HWND(window)):
			return false
		case front != window:
			since = time.Time{}
			w32.SetForegroundWindow(window)
			if time.Since(began) > 500*time.Millisecond && w32.GetForegroundWindow() != window {
				raiseJoined(window, front)
			}
		case since.IsZero():
			since = time.Now()
		case time.Since(since) > 300*time.Millisecond:
			return true
		}
	}
	return true
}

// raiseJoined asks while sharing the input of the program in front, whose wish to give
// the front away Windows always grants.
func raiseJoined(window, front w32.HWND) {
	thread, _ := windows.GetWindowThreadProcessId(windows.HWND(front), nil)
	mine := windows.GetCurrentThreadId()
	_, _, _ = attachThreadInput.Call(uintptr(mine), uintptr(thread), 1)
	w32.BringWindowToTop(window)
	w32.SetForegroundWindow(window)
	_, _, _ = attachThreadInput.Call(uintptr(mine), uintptr(thread), 0)
}
