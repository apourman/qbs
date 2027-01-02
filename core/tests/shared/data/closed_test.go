package data_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/apourman/qbs/core/shared/data"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// linked makes a link at path to folder: on Windows a junction, which needs no right.
func linked(t *testing.T, folder, path string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		if said, err := exec.Command("cmd", "/c", "mklink", "/J", path, folder).CombinedOutput(); err != nil {
			t.Fatal(string(said), err)
		}
	} else if err := os.Symlink(folder, path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNoSandboxGetsAClosedFolder(t *testing.T) {
	disk := t.TempDir()
	at := func(parts ...string) string { return filepath.Join(append([]string{disk}, parts...)...) }
	home, settings := at("home", "sam"), at("home", "sam", ".config", "qbs")
	for _, folder := range []string{filepath.Join(settings, "apps"), at("home", "sam", ".qbs", "sandboxes"), at("home", "sam", ".qbs", "skills"), at("home", "sam", "repos", "harbor"), at("links")} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	there := &madeUp{}
	sandboxes := &data.Counted{
		Sandboxes: there,
		Memory: func() (shared.ComputerMemory, error) {
			return shared.ComputerMemory{TotalMB: 64 * 1024, FreeMB: 64 * 1024}, nil
		},
		Size: func() (shared.SandboxSize, error) { return shared.UsualSandboxSize, nil },
		// The last is not there yet.
		Closed: data.Closed{Home: home, Own: []string{settings, at("home", "sam", ".qbs", "sandboxes"), at("home", "sam", ".local", "share", "qbs", "versions")}},
	}
	whole := filepath.VolumeName(disk) + string(filepath.Separator)
	for name, c := range map[string]struct {
		folder string
		ok     bool
	}{
		"a project":                       {at("home", "sam", "repos", "harbor"), true},
		"a link to one":                   {linked(t, at("home", "sam", "repos", "harbor"), at("links", "harbor")), true},
		"the skills":                      {at("home", "sam", ".qbs", "skills"), true},
		"the whole disk":                  {whole, false},
		"the home folder":                 {home, false},
		"the home folder, written longer": {filepath.Join(home, "repos") + string(filepath.Separator) + "..", false},
		"all homes":                       {at("home"), false},
		"a link to the home folder":       {linked(t, home, at("links", "home")), false},
		"the settings":                    {settings, false},
		"a folder in the settings":        {filepath.Join(settings, "apps"), false},
		"a link to one in the settings":   {linked(t, filepath.Join(settings, "apps"), at("links", "apps")), false},
		"the settings through a link":     {filepath.Join(linked(t, at("home", "sam", ".config"), at("links", "config")), "qbs"), false},
		"what is around the settings":     {at("home", "sam", ".config"), false},
		"the sandboxes and the skills":    {at("home", "sam", ".qbs"), false},
		"a folder that is not there":      {at("home", "sam", "repos", "gone"), false},
	} {
		before := len(there.made)
		err := sandboxes.Start(t.Context(), shared.Sandbox{Name: "one", Folders: []shared.SharedFolder{{Here: c.folder, Inside: "/project"}}})
		if (err == nil) != c.ok || len(there.made)-before != map[bool]int{true: 1}[c.ok] {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What qbs itself keeps is closed, and so is a folder that a later version adds beside it.
func TestWhatQbsKeepsIsClosed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	onWindows := runtime.GOOS == "windows"
	there := &madeUp{}
	sandboxes := &data.Counted{
		Sandboxes: there,
		Memory: func() (shared.ComputerMemory, error) {
			return shared.ComputerMemory{TotalMB: 64 * 1024, FreeMB: 64 * 1024}, nil
		},
		Size:   func() (shared.SandboxSize, error) { return shared.UsualSandboxSize, nil },
		Closed: data.ClosedHere(home, filepath.Join(home, ".qbs"), "qbs"),
	}
	for folder, ok := range map[string]bool{
		"repos/harbor":                     true,
		"AppData/Local/qbs/webview":        !onWindows,
		"AppData/Local/Programs/qbs":       !onWindows,
		"AppData/Local/harbor":             true,
		".qbs/skills":                      true,
		".qbs/skills/review":               true,
		".local/share/qbs/sign-ins/claude": true,
		".qbs":                             false,
		".qbs/forgejo":                     false,
		".qbs/sandboxes":                   false,
		".qbs/new":                         false,
		".config/qbs":                      false,
		".config/qbs/moves":                false,
		".local/share":                     false,
		".local/share/qbs":                 false,
		".local/share/qbs/lanes/harbor":    false,
		".local/share/qbs/versions":        false,
		".local/share/qbs/new":             false,
	} {
		path := filepath.Join(home, filepath.FromSlash(folder))
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := sandboxes.Start(t.Context(), shared.Sandbox{Name: "one", Folders: []shared.SharedFolder{{Here: path, Inside: "/project"}}}); (err == nil) != ok {
			t.Errorf("%s: %v", folder, err)
		}
	}
}
