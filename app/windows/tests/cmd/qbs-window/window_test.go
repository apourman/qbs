//go:build windows

package main_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestItShowsThePageAndLeavesOnlyQbsWhenClosed(t *testing.T) {
	atEachPlace(t, showsThePageAndLeavesOnlyQbs)
}

func showsThePageAndLeavesOnlyQbs(m *machine) {
	t := m.T
	program := m.start()
	m.shows("dark=")

	if told := m.told(); told[0] != "GET /?ticket=1" || len(told) != 2 {
		t.Errorf("the address was opened as %q", told)
	}
	if asked := m.asked(); !slices.Equal(asked, []string{m.question()}) {
		t.Errorf("qbs was asked with %q", asked)
	}
	shown := m.windows()
	if len(shown) != 1 || w32.GetWindowText(shown[0]) != "qbs" {
		t.Fatalf("%d windows, or one not named qbs", len(shown))
	}

	w32.PostMessage(shown[0], w32.WM_CLOSE, 0, 0)
	ends(t, program)
	within(t, 15*time.Second, "WebView2 to end", func() bool { return os.RemoveAll(filepath.Join(m.folder, "qbs")) == nil })
	asked := "wsl.exe"
	if m.place.Beside {
		asked = "qbs.exe"
	}
	if os.Remove(filepath.Join(m.folder, asked)) == nil {
		t.Error("the qbs it started ended with it") // Windows keeps the file of a program that runs
	}
}

func TestItsFrameAndPageFollowDarkMode(t *testing.T) {
	light := uint64(1) // what Windows uses where nothing is set
	if key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE); err == nil {
		if set, _, err := key.GetIntegerValue("AppsUseLightTheme"); err == nil {
			light = set
		}
		_ = key.Close()
	}
	m := newMachine(t)
	m.start()
	m.shows(map[bool]string{true: "dark=true", false: "dark=false"}[light == 0])

	const frameIsDark = 20 // DWMWA_USE_IMMERSIVE_DARK_MODE
	var dark int32
	if err := windows.DwmGetWindowAttribute(windows.HWND(m.windows()[0]), frameIsDark, unsafe.Pointer(&dark), 4); err != nil || (dark != 0) != (light == 0) {
		t.Errorf("the frame is dark: %d, %v; Windows is light: %d", dark, err, light)
	}
}

func TestASecondStartLeavesOneWindow(t *testing.T) { atEachPlace(t, leavesOneWindow) }

func leavesOneWindow(m *machine) {
	t := m.T
	m.start()
	m.shows("dark=")
	first := m.windows()
	w32.ShowWindow(first[0], w32.SW_MAXIMIZE)

	ends(t, m.start())
	if now := m.windows(); !slices.Equal(now, first) || !w32.IsWindowMaximised(now[0]) {
		t.Errorf("windows %v before and %v after, maximised: %v", first, now, w32.IsWindowMaximised(now[0]))
	}

	w32.ShowWindow(first[0], w32.SW_MINIMIZE)
	ends(t, m.start())
	within(t, 5*time.Second, "the window to come back maximised", func() bool { return w32.IsWindowMaximised(first[0]) })
	if told := m.told(); len(told) != 2 {
		t.Errorf("the page was opened again: %q", told)
	}
}

func TestTwoStartsAtOnceLeaveOneWindow(t *testing.T) {
	m := newMachine(t)
	one, other := m.start(), m.start()
	select {
	case err := <-one:
		if err != nil {
			t.Error(err)
		}
	case err := <-other:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("both starts go on")
	}
	m.shows("dark=")
	if shown := m.windows(); len(shown) != 1 {
		t.Errorf("%d windows", len(shown))
	}
}

func TestAStartWhileTheWindowClosesOpensItAgain(t *testing.T) {
	m := newMachine(t)
	first := m.start()
	m.shows("dark=")
	w32.PostMessage(m.windows()[0], w32.WM_CLOSE, 0, 0)
	m.start()
	ends(t, first)
	within(t, 30*time.Second, "the page to be opened again", func() bool { return len(m.told()) == 4 })
}

// Wails turns the browser's own keys off, so this stands for finding on the page too.
func TestTheBrowsersKeysWork(t *testing.T) {
	m := newMachine(t)
	m.start()
	m.shows("dark=")
	window := m.windows()[0]
	// The keys go to whatever is in front, and a second start is what brings the window there.
	within(t, 20*time.Second, "the window to be in front", func() bool {
		ends(t, m.start())
		return w32.GetForegroundWindow() == window
	})

	press(windows.VK_CONTROL, 'A')
	press(windows.VK_CONTROL, 'C')
	m.shows("copied=A%20page")
	press(windows.VK_CONTROL, windows.VK_OEM_PLUS)
	m.shows("zoomed")
}

func TestItSaysWhyThereIsNoPage(t *testing.T) {
	m := newMachine(t)
	m.place.Folder = "nowhere"
	m.start()
	within(t, 20*time.Second, "a window", func() bool { return len(m.windows()) == 1 })
	if asked, _ := filepath.Glob(filepath.Join(m.folder, "asked-*")); len(asked) != 0 {
		t.Error("WSL was started for a folder that is none")
	}
}

var keybdEvent = windows.NewLazySystemDLL("user32.dll").NewProc("keybd_event")

// press holds the keys down in turn, then lets them go.
func press(keys ...uintptr) {
	for _, key := range keys {
		_, _, _ = keybdEvent.Call(key, 0, 0, 0)
	}
	for _, key := range slices.Backward(keys) {
		_, _, _ = keybdEvent.Call(key, 0, 2, 0)
	}
}
