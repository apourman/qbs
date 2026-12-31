// Windows lacks what this installation is made of: its icon is a Linux desktop's, and its paths hold
// none of the backslashes that an icon's command refuses.

//go:build unix

package data_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/apourman/qbs/core/overview/data"
)

func TestUserInstallationPutsAndTakesOnlyItsOwnFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("WSL_DISTRO_NAME", "")
	settings := filepath.Join(home, ".config", "qbs")
	projects := filepath.Join(home, "my code")
	mine := filepath.Join(projects, "mine.txt")
	for _, file := range []string{filepath.Join(settings, "settings.json"), mine} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	installation := data.UserInstallation{Desktop: data.Desktop{Icon: []byte("png"), Licence: []byte("licence"), Notices: []byte("notices")}, Settings: settings}
	program, installed, err := installation.Find()
	if err != nil || installed || program != filepath.Join(home, ".local", "bin", "qbs") {
		t.Fatalf("before: %q, %v, %v", program, installed, err)
	}
	if _, err := installation.Put(); err != nil {
		t.Fatal(err)
	}
	if err := installation.AddIcon(projects); err != nil {
		t.Fatal(err)
	}
	if folder, err := installation.Projects(); err != nil || folder != projects {
		t.Errorf("the icon opens %q, %v, want %q", folder, err, projects)
	}
	share := filepath.Join(home, ".local", "share")
	all := []string{program, filepath.Join(share, "doc", "qbs", "LICENSE"), filepath.Join(share, "doc", "qbs", "THIRD_PARTY_NOTICES.md"),
		filepath.Join(share, "applications", "qbs.desktop"), filepath.Join(share, "icons", "hicolor", "256x256", "apps", "qbs.png")}
	for _, file := range all {
		if _, err := os.Stat(file); err != nil {
			t.Error(err)
		}
	}
	if _, installed, err := installation.Find(); err != nil || !installed {
		t.Errorf("after: %v, %v", installed, err)
	}
	if err := installation.Remove(); err != nil {
		t.Fatal(err)
	}
	for _, file := range append(all, settings) {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("%s stays: %v", file, err)
		}
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error(err)
	}
}
