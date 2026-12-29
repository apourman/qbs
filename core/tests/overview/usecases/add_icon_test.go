package usecases_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"

	app "github.com/apourman/qbs/core/overview/usecases"
)

// menu is a desktop that keeps what was added to it. Its processor is "" where qbs has no
// window of its own.
type menu struct {
	desktop
	processor string
	full      bool // whether nothing more can be installed
	added     []string
}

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
		out, err := app.NewAddIconUseCase(&c.menu, c.releases, c.version).Execute("/folder")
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
