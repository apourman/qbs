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

const installedIn, notesIn = `C:\Programs\qbs`, `C:\notes`

// computer is a Windows that keeps what was done to it.
type computer struct {
	icon      overview.Icon
	installed bool
	blocked   bool // whether the window cannot be written
	did       []string
}

func (c *computer) Find() (string, bool, error)        { return installedIn, c.installed, nil }
func (c *computer) Icon() (overview.Icon, bool, error) { return c.icon, c.icon.Target != "", nil }
func (c *computer) Put() (string, error)               { c.did = append(c.did, "put qbs"); return installedIn, nil }

func (c *computer) PutWindow(program []byte, version string) error {
	if c.blocked {
		return errors.New("access denied")
	}
	c.did = append(c.did, "put "+string(program)+" "+version)
	return nil
}

func (c *computer) PutLinux(archive []byte, version string) error {
	c.did = append(c.did, "put "+string(archive)+" "+version)
	return nil
}

func (c *computer) Open(projects string) error {
	c.did = append(c.did, "open "+projects)
	return nil
}

func (c *computer) Notes() (string, error) { return notesIn, nil }

func (c *computer) AddWindowIcon(projects string) error {
	c.did = append(c.did, "window icon for "+projects)
	return nil
}

func (c *computer) AddBrowserIcon(args ...string) error {
	c.did = append(c.did, "browser icon: "+strings.Join(args, " "))
	return nil
}

func (c *computer) Remove(icon bool) error {
	c.did = append(c.did, fmt.Sprintf("remove, icon too: %v", icon))
	return nil
}

var wslIcon = overview.Icon{Target: `C:\qbs\qbs-window.exe`, Arguments: `Ubuntu "/usr/bin/qbs" "/code"`}

func TestInstallQbs(t *testing.T) {
	const file = "qbs-window_1.2.3_windows_amd64.exe"
	listed := published{file: "window", "SHA256SUMS": fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("window")), file)}
	changed := published{file: "changed", "SHA256SUMS": listed["SHA256SUMS"]}
	const windowed, browser = "put qbs, put window 1.2.3, window icon for C:\\code", "browser icon: app --from-icon C:\\code"
	for name, c := range map[string]struct {
		computer computer
		releases published
		choice   app.IconChoice
		did      string
		asks     bool
		why      string // part of what is said of the missing window, or of the error
	}{
		"a release":            {computer{}, listed, app.AskWhichQbs, windowed, false, ""},
		"offline":              {computer{}, nil, app.AskWhichQbs, "put qbs, " + browser, false, "offline"},
		"window blocked":       {computer{blocked: true}, listed, app.AskWhichQbs, "put qbs, " + browser, false, "access denied"},
		"another checksum":     {computer{}, changed, app.AskWhichQbs, "", false, "checksum"},
		"a WSL icon":           {computer{icon: wslIcon}, listed, app.AskWhichQbs, "", true, ""},
		"take the WSL icon":    {computer{icon: wslIcon}, listed, app.IconOpensThisQbs, windowed, false, ""},
		"leave the WSL icon":   {computer{icon: wslIcon}, listed, app.IconStays, "put qbs, put window 1.2.3", false, ""},
		"leave, none in WSL":   {computer{}, listed, app.IconStays, windowed, false, ""},
		"an icon of this kind": {computer{icon: overview.Icon{Target: installedIn + `\qbs-window.exe`, Arguments: `"C:\old"`}}, listed, app.AskWhichQbs, windowed, false, ""},
	} {
		done, err := app.NewInstallQbsUseCase(&c.computer, c.releases, "1.2.3", "amd64").Execute(app.InstallQbsInput{Projects: `C:\code`, Icon: c.choice})
		if did := strings.Join(c.computer.did, ", "); did != c.did {
			t.Errorf("%s: did %q, want %q", name, did, c.did)
		}
		if done.Asks != c.asks || done.Kept != (name == "leave the WSL icon") {
			t.Errorf("%s: asks %v, kept %v", name, done.Asks, done.Kept)
		}
		said := errors.Join(err, done.NoWindow)
		if (said == nil) != (c.why == "") || said != nil && !strings.Contains(said.Error(), c.why) {
			t.Errorf("%s: said %v, want %q", name, said, c.why)
		}
	}
}

func TestInstallQbsPutsTheQbsForLinuxBesideItAndOpens(t *testing.T) {
	const window, linux = "qbs-window_1.2.3_windows_amd64.exe", "qbs_1.2.3_linux_amd64.tar.gz"
	sums := fmt.Sprintf("%x  %s\n%x  %s\n", sha256.Sum256([]byte("window")), window, sha256.Sum256([]byte("linux")), linux)
	var c computer
	_, err := app.NewInstallQbsUseCase(&c, published{window: "window", linux: "linux", "SHA256SUMS": sums}, "1.2.3", "amd64").
		Execute(app.InstallQbsInput{Projects: `C:\code`, Open: true})
	want := `put qbs, put window 1.2.3, put linux 1.2.3, window icon for C:\code, open C:\code`
	if did := strings.Join(c.did, ", "); err != nil || did != want {
		t.Errorf("did %q, %v, want %q", did, err, want)
	}
	c = computer{}
	_, err = app.NewInstallQbsUseCase(&c, published{window: "window", linux: "another", "SHA256SUMS": sums}, "1.2.3", "amd64").
		Execute(app.InstallQbsInput{Projects: `C:\code`})
	if err == nil || len(c.did) > 0 {
		t.Errorf("a changed qbs for Linux: did %q, %v", c.did, err)
	}
}
