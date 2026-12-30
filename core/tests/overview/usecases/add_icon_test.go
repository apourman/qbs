package usecases_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"

	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
)

// menu is a desktop that keeps what was added to it. Its processor is "" where qbs has no
// window of its own.
type menu struct {
	desktop
	processor string
	full      bool // whether nothing more can be installed
	unnoted   bool // whether the version of a window cannot be kept
	icon      overview.Icon
	added     []string
}

func (m *menu) StartMenuIcon() (overview.Icon, bool, error) { return m.icon, m.icon.Target != "", nil }

func (m *menu) OwnWindowRuns() (string, bool) { return m.processor, m.processor != "" }

func (m *menu) AddIcon(args ...string) (string, error) {
	m.added = append(m.added, strings.Join(args, " "))
	return "the menu", nil
}

func (m *menu) AddWindowIcon(program []byte, version, folder string) (string, error) {
	if m.full {
		return "", errors.New("no space left")
	}
	m.added = append(m.added, string(program)+" "+version+" for "+folder)
	return "the menu", nil
}

// published holds the files of release 1.2.3.
type published map[string]string

func (p published) Download(version, name string) ([]byte, error) {
	file, ok := p[name]
	if !ok || version != "1.2.3" {
		return nil, errors.New("offline")
	}
	return []byte(file), nil
}

func TestAddIconFallsBackToTheBrowserUnlessTheWindowIsWrong(t *testing.T) {
	const file, browser = "qbs-window_1.2.3_windows_arm64.exe", "app --from-icon /folder"
	listed := func(content string) string { return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(content)), file) }
	whole := published{file: "window", "SHA256SUMS": listed("window")}
	for name, c := range map[string]struct {
		menu     menu
		releases published
		version  string
		added    string // "" when nothing may change
		why      string // part of what is said of the missing window, or of the error
	}{
		"a release":        {menu{processor: "arm64"}, whole, "1.2.3", "window 1.2.3 for /folder", ""},
		"no such window":   {menu{}, whole, "1.2.3", browser, ""},
		"offline":          {menu{processor: "arm64"}, nil, "1.2.3", browser, "offline"},
		"no checksums":     {menu{processor: "arm64"}, published{file: "window"}, "1.2.3", browser, "offline"},
		"not a release":    {menu{processor: "arm64"}, whole, "dev", browser, "dev"},
		"cannot install":   {menu{processor: "arm64", full: true}, whole, "1.2.3", browser, "no space left"},
		"another checksum": {menu{processor: "arm64"}, published{file: "changed", "SHA256SUMS": listed("window")}, "1.2.3", "", "checksum"},
		"not listed":       {menu{processor: "arm64"}, published{file: "window", "SHA256SUMS": ""}, "1.2.3", "", "checksum"},
	} {
		out, err := app.NewAddIconUseCase(&c.menu, c.releases, c.version).Execute(app.AddIconInput{Folder: "/folder"})
		if added := strings.Join(c.menu.added, ", "); added != c.added {
			t.Errorf("%s: added %q, want %q", name, added, c.added)
		}
		if (err != nil) != (c.added == "") {
			t.Errorf("%s: %v", name, err)
		}
		said := errors.Join(err, out.NoWindow)
		if (said == nil) != (c.why == "") || said != nil && !strings.Contains(said.Error(), c.why) {
			t.Errorf("%s: said %v, want %q", name, said, c.why)
		}
	}
}

func TestAddIconLeavesTheIconOfQbsOnWindowsUntilTheAnswerIsYes(t *testing.T) {
	const file = "qbs-window_1.2.3_windows_amd64.exe"
	listed := published{file: "window", "SHA256SUMS": fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("window")), file)}
	changed := published{file: "changed", "SHA256SUMS": listed["SHA256SUMS"]}
	windows := overview.Icon{Target: installedIn + `\qbs-window.exe`, Arguments: `"C:\code"`}
	const icon, window = "window 1.2.3 for /folder", "window 1.2.3"
	for name, c := range map[string]struct {
		icon     overview.Icon
		releases published
		choice   app.IconChoice
		added    string
		asks     bool
		kept     bool
		why      string // part of what is said of the missing window, or of the error
	}{
		"asked":                {windows, listed, app.AskWhichQbs, "", true, false, ""},
		"taken":                {windows, listed, app.IconOpensThisQbs, icon, false, false, ""},
		"taken, offline":       {windows, nil, app.IconOpensThisQbs, "app --from-icon /folder", false, false, "offline"},
		"left":                 {windows, listed, app.IconStays, window, false, true, ""},
		"left, offline":        {windows, nil, app.IconStays, "", false, true, "offline"},
		"left, changed window": {windows, changed, app.IconStays, "", false, false, "checksum"},
		"an icon of its own":   {wslIcon, listed, app.AskWhichQbs, icon, false, false, ""},
		"nothing to leave":     {overview.Icon{}, listed, app.IconStays, icon, false, false, ""},
	} {
		m := menu{processor: "amd64", icon: c.icon}
		out, err := app.NewAddIconUseCase(&m, c.releases, "1.2.3").Execute(app.AddIconInput{Folder: "/folder", Icon: c.choice})
		if added := strings.Join(m.added, ", "); added != c.added {
			t.Errorf("%s: added %q, want %q", name, added, c.added)
		}
		if out.Asks != c.asks || out.Kept != c.kept {
			t.Errorf("%s: asks %v, kept %v", name, out.Asks, out.Kept)
		}
		said := errors.Join(err, out.NoWindow)
		if (said == nil) != (c.why == "") || said != nil && !strings.Contains(said.Error(), c.why) {
			t.Errorf("%s: said %v, want %q", name, said, c.why)
		}
	}
}

// The window is in place also without the note of its version, so it is not said to be missing.
func TestAddIconSaysNoWindowIsMissingWhereOnlyItsNoteIs(t *testing.T) {
	const file = "qbs-window_1.2.3_windows_amd64.exe"
	listed := published{file: "window", "SHA256SUMS": fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("window")), file)}
	m := menu{processor: "amd64", unnoted: true, icon: overview.Icon{Target: installedIn + `\qbs-window.exe`, Arguments: `"C:\code"`}}
	out, err := app.NewAddIconUseCase(&m, listed, "1.2.3").Execute(app.AddIconInput{Folder: "/folder", Icon: app.IconStays})
	if err != nil || out.NoWindow != nil || !out.Kept {
		t.Errorf("kept %v, no window %v, %v", out.Kept, out.NoWindow, err)
	}
}
