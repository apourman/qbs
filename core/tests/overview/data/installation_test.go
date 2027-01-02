package data_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	overviewfiles "github.com/apourman/qbs/core/overview/data"
	overview "github.com/apourman/qbs/core/overview/domain"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// The real Start menu, registry and PowerShell, under a name of the run's own.
func TestInstallationPutsQbsOnWindowsAndTakesItAllAway(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("it changes the Start menu and PATH of a Windows account, so it runs on GitHub's Windows machine only")
	}
	local := machine.Resolved(t, t.TempDir()) // the icon names folders by their long names
	t.Setenv("LOCALAPPDATA", local)
	installation := overviewfiles.Installation{
		Name:     "qbs-test-" + strconv.Itoa(os.Getpid()),
		Desktop:  overviewfiles.Desktop{Icon: []byte("png"), Notices: []byte("licences"), Licence: []byte("licence")},
		Settings: filepath.Join(t.TempDir(), "qbs"),
	}
	// The folder's name has a space and a letter outside English, as a user's name may.
	projects := `C:\my códe\`
	if err := os.MkdirAll(installation.Settings, 0o700); err != nil {
		t.Fatal(err)
	}
	before, installed, err := installation.Find()
	if err != nil || installed {
		t.Fatalf("before: %q, %v, %v", before, installed, err)
	}
	t.Cleanup(func() { _ = installation.Remove(true) })

	folder, err := installation.Put()
	if err != nil {
		t.Fatal(err)
	}
	if _, installed, err := installation.Find(); err != nil || !installed {
		t.Errorf("after putting it: %v, %v", installed, err)
	}
	is := func(path string, want bool) {
		t.Helper()
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) == want {
			t.Errorf("%s: there %v, want %v", path, !want, want)
		}
	}
	is(filepath.Join(folder, "qbs.exe"), true)
	if err := installation.PutWindow([]byte("window"), "1.2.3"); err != nil {
		t.Fatal(err)
	}
	// A second time, over what is there.
	if _, err := installation.Put(); err != nil {
		t.Fatal(err)
	}
	icon := func(want overview.Icon) {
		t.Helper()
		got, found, err := installation.Icon()
		if err != nil || !found || !strings.EqualFold(got.Target, want.Target) || got.Arguments != want.Arguments {
			t.Errorf("the icon is %+v, %v, %v; want %+v", got, found, err, want)
		}
	}
	if err := installation.AddBrowserIcon("app", "--from-icon", projects); err != nil {
		t.Fatal(err)
	}
	icon(overview.Icon{Target: filepath.Join(folder, "qbs.exe"), Arguments: `"app" "--from-icon" "C:\my códe\\"`})
	if err := installation.AddWindowIcon(projects); err != nil {
		t.Fatal(err)
	}
	icon(overview.Icon{Target: filepath.Join(folder, "qbs-window.exe"), Arguments: `"C:\my códe\\"`})

	if err := installation.Remove(true); err != nil {
		t.Fatal(err)
	}
	if _, found, err := installation.Icon(); found || err != nil {
		t.Errorf("the icon is still there: %v", err)
	}
	if _, installed, err := installation.Find(); installed || err != nil {
		t.Errorf("still installed: %v", err)
	}
	is(folder, false)
	is(installation.Settings, false)
}
