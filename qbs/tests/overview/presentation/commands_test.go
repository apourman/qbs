package presentation_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	overviewfiles "github.com/apourman/qbs/qbs/overview/data"
	overview "github.com/apourman/qbs/qbs/overview/domain"
	"github.com/apourman/qbs/qbs/overview/presentation"
	app "github.com/apourman/qbs/qbs/overview/usecases"
)

type noProject struct{}

func (noProject) Execute(string) (string, string, error) { return "", "", os.ErrNotExist }

type noHold struct{}

func (noHold) Execute(string) func() { return func() {} }

// running finds an app that runs already, so that the command ends without serving.
type running struct{}

func (running) Execute(string) (string, bool) { return "50000", true }

type anyKey struct{}

func (anyKey) Execute() (overview.Key, error) { return overview.Key("key"), nil }

type noWindow struct{}

func (noWindow) Execute(string) {}

func TestStartSaysWhenTheWindowsBrowserIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("wslinfo is stood in for by a shell script")
	}
	commands := presentation.Commands{
		FindBacklog:         noProject{},
		OpenWindow:          noWindow{},
		HoldFolder:          noHold{},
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

func (s *shown) Execute(url string) { *s = append(*s, "window") }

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
