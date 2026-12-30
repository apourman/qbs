package usecases_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

func (m *menu) ReplaceWindow(program []byte, version string) error {
	if m.full {
		return errors.New("no space left")
	}
	m.added = append(m.added, string(program)+" "+version)
	if m.unnoted {
		return overview.UnnotedWindow{Why: errors.New("no note")}
	}
	return nil
}

func TestUpdateWindowReplacesOnlyAnOlderWindow(t *testing.T) {
	const file = "qbs-window_1.2.3_windows_arm64.exe"
	whole := published{file: "window", "SHA256SUMS": fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("window")), file)}
	of := func(version string) installedWindow {
		return installedWindow{window: overview.Window{Installed: true, Version: version}, here: true}
	}
	silent := errors.New("Windows says nothing")
	older, current := shared.Part{Installed: true, Behind: true}, shared.Part{Installed: true}
	for name, c := range map[string]struct {
		window   installedWindow
		releases published
		version  string
		full     bool
		replaced string
		want     shared.Part
		why      string // part of the error
	}{
		"older":                  {of("1.2.2"), whole, "1.2.3", false, "window 1.2.3", older, ""},
		"no note":                {of(""), whole, "1.2.3", false, "window 1.2.3", older, ""},
		"current":                {of("1.2.3"), nil, "1.2.3", false, "", current, ""},
		"newer":                  {of("1.3.0"), nil, "1.2.3", false, "", current, ""},
		"not installed":          {installedWindow{here: true}, nil, "1.2.3", false, "", shared.Part{}, ""},
		"outside WSL":            {installedWindow{}, nil, "1.2.3", false, "", shared.Part{}, ""},
		"not a release":          {of(""), whole, "dev", false, "", shared.Part{}, ""},
		"Windows says nothing":   {installedWindow{here: true, err: silent}, whole, "1.2.3", false, "", shared.Part{}, ""},
		"there but unreadable":   {installedWindow{window: overview.Window{Installed: true}, here: true, err: silent}, whole, "1.2.3", false, "", older, "says nothing"},
		"offline":                {of("1.2.2"), nil, "1.2.3", false, "", older, "offline"},
		"another checksum":       {of("1.2.2"), published{file: "changed", "SHA256SUMS": whole["SHA256SUMS"]}, "1.2.3", false, "", older, "checksum"},
		"it cannot be installed": {of("1.2.2"), whole, "1.2.3", true, "", older, "no space left"},
	} {
		desktop := &menu{processor: "arm64", full: c.full}
		begun := 0
		got, err := app.NewUpdateWindowUseCase(c.window, desktop, c.releases, c.version).Execute(func() { begun++ })
		if replaces := c.replaced != "" || c.why != "" && c.why != "says nothing"; begun != 1 && replaces || begun != 0 && !replaces {
			t.Errorf("%s: it said %d times that it begins", name, begun)
		}
		if replaced := strings.Join(desktop.added, ", "); replaced != c.replaced {
			t.Errorf("%s: put %q in place, want %q", name, replaced, c.replaced)
		}
		if got.Installed != c.want.Installed || got.Behind != c.want.Behind {
			t.Errorf("%s: it found %+v, want %+v", name, got, c.want)
		}
		if (err == nil) != (c.why == "") || err != nil && !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v, want %q", name, err, c.why)
		}
	}
}
