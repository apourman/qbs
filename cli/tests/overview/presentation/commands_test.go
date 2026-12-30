package presentation_test

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/cli/overview/presentation"
	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
)

type noProject struct{}

func (noProject) Execute(string) (string, string, error) { return "", "", os.ErrNotExist }

type noHold struct{}

func (noHold) Execute(string) func() { return func() {} }

// running finds an app that runs already, so that the command ends without serving.
type running struct{}

func (running) Execute(string) (string, time.Time, bool) { return "50000", time.Time{}, true }

// firstRun took no other qbs's place.
type firstRun struct{}

func (firstRun) Execute() ([]net.Listener, bool) { return nil, false }

type anyKey struct{}

func (anyKey) Execute() (overview.Key, error) { return overview.Key("key"), nil }

type noWindow struct{}

func (noWindow) Execute(app.OpenWindowInput) {}

func TestStartSaysWhenTheWindowsBrowserIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no wslinfo: this is what qbs does in WSL")
	}
	commands := presentation.Commands{
		FindBacklog:         noProject{},
		OpenWindow:          noWindow{},
		HoldFolder:          noHold{},
		TakePlace:           firstRun{},
		FindApp:             running{},
		FindCurrentApp:      running{},
		ReadKey:             anyKey{},
		CheckWindowsBrowser: app.NewCheckWindowsBrowserUseCase(overviewfiles.Networking{}),
	}
	folder := t.TempDir()
	starts := map[string]func(out *bytes.Buffer) error{
		"qbs app --window": func(out *bytes.Buffer) error {
			return commands.Run([]string{"--window", folder}, func() (string, error) { return folder, nil }, out)
		},
		"qbs backlog": func(out *bytes.Buffer) error { return commands.Board(filepath.Join(folder, "one"), out) },
	}
	// "" stands for a computer without wslinfo.
	for mode, refused := range map[string]bool{"consomme": true, "virtioproxy": true, "mirrored": false, "nat": false, "": false} {
		bin := t.TempDir()
		if mode != "" {
			script := "#!/bin/sh\n[ \"$1\" = --networking-mode ] && echo " + mode + "\n"
			if err := os.WriteFile(filepath.Join(bin, "wslinfo"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin)
		for command, start := range starts {
			var out bytes.Buffer
			if err := start(&out); err != nil {
				t.Fatal(command, err)
			}
			said := 0
			for line := range strings.Lines(out.String()) {
				if strings.Contains(line, mode+" networking") && strings.Contains(line, "networkingMode=mirrored") && strings.Contains(line, "restart WSL") {
					said++
				}
			}
			if want := map[bool]int{true: 1}[refused]; said != want {
				t.Errorf("%s under %q said it %d times, want %d:\n%s", command, mode, said, want, out.String())
			}
		}
	}
}

// shown keeps what would be on the screen, in order.
type shown []string

func (s *shown) Execute(app.OpenWindowInput) { *s = append(*s, "window") }

type box struct{ shown *shown }

func (b box) Execute(message string) error {
	*b.shown = append(*b.shown, message)
	return nil
}

type mode overview.NetworkingMode

func (m mode) Mode() (overview.NetworkingMode, error) { return overview.NetworkingMode(m), nil }

func TestOnlyTheIconSaysWhyTheWindowStaysEmpty(t *testing.T) {
	folder := t.TempDir()
	for _, c := range []struct {
		option string
		mode   mode
		boxes  int
	}{
		{"--from-icon", "consomme", 1},
		{"--from-icon", "virtioproxy", 1},
		{"--from-icon", "mirrored", 0},
		// An agent or script, and an icon of an older qbs.
		{"--window", "consomme", 0},
	} {
		var screen shown
		commands := presentation.Commands{
			FindBacklog:         noProject{},
			OpenWindow:          &screen,
			HoldFolder:          noHold{},
			TakePlace:           firstRun{},
			FindApp:             running{},
			ReadKey:             anyKey{},
			CheckWindowsBrowser: app.NewCheckWindowsBrowserUseCase(c.mode),
			ShowMessage:         box{&screen},
		}
		if err := commands.Run([]string{c.option, folder}, func() (string, error) { return folder, nil }, io.Discard); err != nil {
			t.Fatal(c.option, err)
		}
		// The window comes first, so that the box is not behind it.
		if len(screen) != 1+c.boxes || screen[0] != "window" {
			t.Errorf("%s under %s showed %q", c.option, c.mode, screen)
		} else if c.boxes == 1 && !strings.Contains(screen[1], "networkingMode=mirrored") {
			t.Errorf("%s under %s said %q", c.option, c.mode, screen[1])
		}
	}
}

type icon struct{}

func (icon) Execute(string) (app.AddIconOutput, error) {
	return app.AddIconOutput{Where: "the menu"}, nil
}

// once keeps what is written first and then fails, so that qbs app says where
// it serves and serves nothing.
type once struct{ said strings.Builder }

func (o *once) Write(p []byte) (int, error) {
	o.said.Write(p)
	return 0, io.ErrClosedPipe
}

type noRecord struct{}

func (noRecord) Execute(app.RecordAppInput) error { return nil }

func TestAppKeepsAFolderNameToItsLine(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "a\x1b[2J\nb")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Skip("this system has no such folder names, as Windows has no control characters in them:", err)
	}
	commands := presentation.Commands{
		FindBacklog:    noProject{},
		AddIcon:        icon{},
		HoldFolder:     noHold{},
		TakePlace:      firstRun{},
		FindCurrentApp: running{},
		RecordApp:      noRecord{},
		ReadKey:        anyKey{},
		Address:        "127.0.0.1:0",
		// No Windows, so nothing refuses its browser.
		CheckWindowsBrowser: app.NewCheckWindowsBrowserUseCase(mode("")),
	}
	cwd := func() (string, error) { return folder, nil }
	var added, board bytes.Buffer
	if err := commands.Run([]string{"--icon"}, cwd, &added); err != nil {
		t.Fatal(err)
	}
	if err := commands.Board(folder, &board); err != nil {
		t.Fatal(err)
	}
	var all once
	if err := commands.Run(nil, cwd, &all); err != io.ErrClosedPipe {
		t.Fatal(err)
	}
	for start, said := range map[string]string{"Added qbs to the menu. It opens the projects in ": added.String(), "Board of a?[2J?b: http://": board.String(), "All projects in ": all.said.String()} {
		line, _, _ := strings.Cut(said, "\n")
		if !strings.HasPrefix(line, start) || !strings.Contains(line, "a?[2J?b") || strings.Contains(said, "\x1b") {
			t.Errorf("app says %q, want a line starting %q that holds the folder's name", said, start)
		}
	}
	// The address still prints as it is.
	if !strings.Contains(board.String(), "/p/a%1B%5B2J%0Ab/?ticket=") {
		t.Errorf("the board's address is not in %q", board.String())
	}
}

// served keeps what qbs app would serve its page as.
type served struct {
	as   overview.Running
	port string
}

func (s *served) Serve(listeners []net.Listener, port string, _ overview.Key, as overview.Running) error {
	for _, listener := range listeners {
		listener.Close()
	}
	s.as, s.port = as, port
	return nil
}

type noApp struct{}

func (noApp) Execute(string) (string, time.Time, bool) { return "", time.Time{}, false }

// The page tells whoever sits at a terminal something else than whoever clicked an icon.
func TestPageKnowsWhetherItWasStartedInATerminal(t *testing.T) {
	folder := t.TempDir()
	for start, want := range map[string]bool{"": true, "backlog": true, "--window": false, "--from-icon": false, "--address": false} {
		page := &served{}
		commands := presentation.Commands{
			FindBacklog: noProject{}, ServePage: page, OpenWindow: noWindow{}, HoldFolder: noHold{}, TakePlace: firstRun{}, FindApp: noApp{}, FindCurrentApp: noApp{},
			RecordApp: noRecord{}, ReadKey: anyKey{}, Address: "127.0.0.1:0", CheckWindowsBrowser: app.NewCheckWindowsBrowserUseCase(mode("")),
		}
		var err error
		if start == "backlog" {
			err = commands.Board(filepath.Join(folder, "one"), io.Discard)
		} else {
			err = commands.Run(strings.Fields(start+" "+folder), func() (string, error) { return folder, nil }, io.Discard)
		}
		if err != nil || page.as.InTerminal != want || page.as.Folder != folder || page.as.Started.IsZero() {
			t.Errorf("%q serves as %+v, %v, want in a terminal: %v", start, page.as, err, want)
		}
	}
}

// after is the start of a qbs that took the place of another, which listened on port.
type after struct{ port net.Listener }

func (a after) Execute() ([]net.Listener, bool) { return []net.Listener{a.port}, true }

// asksNobody fails when it is asked, since the qbs at the port is the one that asks.
type asksNobody struct{ *testing.T }

func (a asksNobody) Execute(string) (string, time.Time, bool) {
	a.Error("it asked what is at its port")
	return "", time.Time{}, false
}

func TestOneThatTookAnothersPlaceSaysAndOpensNothing(t *testing.T) {
	folder := t.TempDir()
	for _, start := range []string{"", "--window", "--from-icon", "--address"} {
		port, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		var (
			page   served
			screen shown
			out    strings.Builder
		)
		commands := presentation.Commands{
			FindBacklog: noProject{}, ServePage: &page, OpenWindow: &screen, OpenPage: opensPage{&screen}, HoldFolder: noHold{}, TakePlace: after{port},
			FindApp: asksNobody{t}, FindCurrentApp: asksNobody{t}, ReadKey: anyKey{}, Address: "127.0.0.1:0", CheckWindowsBrowser: app.NewCheckWindowsBrowserUseCase(mode("consomme")), ShowMessage: box{&screen},
		}
		err = commands.Run(strings.Fields(start+" "+folder), func() (string, error) { return folder, nil }, &out)
		if _, at, _ := net.SplitHostPort(port.Addr().String()); err != nil || page.port != at || page.as.Folder != folder || page.as.InTerminal != (start == "") {
			t.Errorf("%q serves %+v at %s, %v, want at %s", start, page.as, page.port, err, at)
		}
		if len(screen) != 0 || out.Len() != 0 {
			t.Errorf("%q opened %q and said %q", start, screen, out.String())
		}
	}
}

type opensPage struct{ *shown }

func (o opensPage) Execute(string) { *o.shown = append(*o.shown, "page") }

// installing answers as an install does where a qbs in WSL has the icon.
type installing struct{ choices *[]app.IconChoice }

func (i installing) Execute(in app.InstallQbsInput) (app.InstalledQbs, error) {
	*i.choices = append(*i.choices, in.Icon)
	return app.InstalledQbs{WSL: "Ubuntu", Asks: in.Icon == app.AskWhichQbs, Kept: in.Icon == app.IconStaysWithWSL, Folder: "folder of qbs"}, nil
}

func TestAppIconOnWindowsAsksWhichQbsTheIconOpens(t *testing.T) {
	folder := t.TempDir()
	cwd := func() (string, error) { return folder, nil }
	for answer, want := range map[string]struct {
		choice app.IconChoice
		says   string
	}{
		"y\n":   {app.IconOpensThisQbs, "qbs in Ubuntu still opens with: qbs app --window"},
		"YES\n": {app.IconOpensThisQbs, "Added qbs to the Windows Start menu"},
		"n\n":   {app.IconStaysWithWSL, "still opens qbs in Ubuntu. This qbs opens with: qbs app --window"},
		"":      {app.IconStaysWithWSL, "still opens qbs in Ubuntu"}, // nobody there to ask
	} {
		var choices []app.IconChoice
		var said strings.Builder
		commands := presentation.Commands{FindBacklog: noProject{}, InstallQbs: installing{&choices}, Input: strings.NewReader(answer)}
		if err := commands.Run([]string{"--icon", folder}, cwd, &said); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(choices, []app.IconChoice{app.AskWhichQbs, want.choice}) || !strings.Contains(said.String(), want.says) ||
			!strings.Contains(said.String(), "[y/N]") || !strings.Contains(said.String(), "qbs uninstall") {
			t.Errorf("answered %q: chose %v and said %q", answer, choices, said.String())
		}
	}
}

type uninstalled app.UninstalledQbs

func (u uninstalled) Execute() (app.UninstalledQbs, error) { return app.UninstalledQbs(u), nil }

type failedUninstall struct{}

func (failedUninstall) Execute() (app.UninstalledQbs, error) {
	return app.UninstalledQbs{}, errors.New("access denied")
}

func TestUninstallSaysWhatWentAndWhatStays(t *testing.T) {
	for name, c := range map[string]struct {
		uninstall presentation.UninstallQbs
		says      string
	}{
		"all":        {uninstalled{Installed: true, Icon: true}, "its PATH entry and its icon.\nYour projects and saved notes are where they were"},
		"no icon":    {uninstalled{Installed: true}, "and its PATH entry.\nYour projects and saved notes are where they were"},
		"WSL's icon": {uninstalled{Installed: true, WSL: "Ubuntu"}, "opens qbs in Ubuntu, so it stays"},
		"nothing":    {uninstalled{}, "nothing to take away"},
		"elsewhere":  {nil, "this is not Windows"},
		"failed":     {failedUninstall{}, "access denied"},
	} {
		var said strings.Builder
		err := presentation.Commands{UninstallQbs: c.uninstall}.Uninstall(nil, &said)
		if err != nil {
			said.WriteString(err.Error())
		}
		if !strings.Contains(said.String(), c.says) {
			t.Errorf("%s: said %q, want %q", name, said.String(), c.says)
		}
	}
}
