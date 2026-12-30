package qbs_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	web "github.com/apourman/qbs/app/shared/presentation"
	"github.com/apourman/qbs/tools/testkit/machine"
)

// Without its own window, qbs is started by the icon and opens one of a browser.
func TestAppIconStartsThisProgramInWSL(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no wslpath: this is what qbs does in WSL")
	}
	machine.Releases(t, version, nil).Offline = true
	folder, bin, windows := machine.Projects(t, map[string]string{"my repos/one/.specs/x/spec.md": "# X"}), t.TempDir(), t.TempDir()
	repos := filepath.Join(folder, "my repos")
	machine.Program(t, bin, "wslpath", "", `case $2 in 'C:\Users\me\Local') echo '`+windows+`' ;; *) echo "W:$2" ;; esac`)
	asked := machine.Program(t, bin, "powershell.exe", "QBS_ICON QBS_PROGRAM QBS_ARGUMENTS WSLENV", `case "$*" in *GetFolderPath*Local*) printf 'C:\\Users\\me\\Local\r\n' ;; *) printf 'C:\\Start\\qbs.lnk\r\n' ;; esac`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	var out bytes.Buffer
	icon := func(folderOrOption string, rest ...string) error {
		return runQbs(folder, append([]string{"app", folderOrOption}, rest...), nil, &out, io.Discard)
	}
	if err := icon("--icon", "my repos"); err != nil {
		t.Fatal(err)
	}
	path, _ := program()
	said := machine.Eventually(t, asked, 1)
	for _, want := range []string{
		`QBS_ARGUMENTS=-d Ubuntu --cd "~" --shell-type login -- "` + path + `" "app" "--from-icon" "` + repos + `"`,
		"QBS_ICON=W:" + filepath.Join(windows, "qbs", "qbs.ico"), "wslg.exe", "QBS_PROGRAM=\n",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("no %q in\n%s", want, said)
		}
	}
	if !strings.Contains(out.String(), "Start menu") || !strings.Contains(out.String(), repos) || !strings.Contains(out.String(), "browser window, because") || !strings.Contains(out.String(), "download qbs-window_") {
		t.Errorf("said %q", out.String())
	}
	ico, err := os.ReadFile(filepath.Join(windows, "qbs", "qbs.ico"))
	if err != nil {
		t.Fatal(err)
	}
	if at := binary.LittleEndian.Uint32(ico[18:]); int(at) != 22 || !bytes.Equal(ico[at:], web.Icon) {
		t.Errorf("the icon file does not hold the icon: it starts at %d", at)
	}

	// Ubuntu's shell reads the command, so a name must not mean something to it.
	odd := filepath.Join(folder, "a$HOME")
	if err := os.Mkdir(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := icon("--icon", odd); err == nil || !strings.Contains(err.Error(), "$") {
		t.Errorf("a folder with $ in its name: %v", err)
	}
	if err := icon("--nonsense"); err == nil {
		t.Error("an unknown option was taken")
	}
}

func TestAppIconIsInTheMenuOfALinuxDesktop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Windows has no Linux desktop, whose menu reads these files")
	}
	home := machine.Projects(t, map[string]string{"my repos/one/.specs/x/spec.md": "# X"})
	repos := filepath.Join(home, "my repos")
	machine.Home(t, home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("WSL_DISTRO_NAME", "")
	path, err := program()
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{filepath.Join(home, ".local", "share"), filepath.Join(home, "data")} {
		var out bytes.Buffer
		if err := runQbs(home, []string{"app", "--icon", repos}, nil, &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		icon := filepath.Join(data, "icons", "hicolor", "256x256", "apps", "qbs.png")
		entry, err := os.ReadFile(filepath.Join(data, "applications", "qbs.desktop"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"[Desktop Entry]\n", "\nType=Application\n", "\nName=qbs\n", "\nTerminal=false\n", "\nIcon=" + icon + "\n", `
Exec="` + path + `" "app" "--from-icon" "` + repos + `"
`} {
			if !strings.Contains(string(entry), want) {
				t.Errorf("no %q in\n%s", want, entry)
			}
		}
		if png, _ := os.ReadFile(icon); !bytes.Equal(png, web.Icon) {
			t.Error("the icon is not qbs's")
		}
		if !strings.Contains(out.String(), "menu") {
			t.Errorf("said %q", out.String())
		}
		t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data")) // for the second time round
	}
}

func TestAppPagesHaveTheIcon(t *testing.T) {
	h := page(t, program, machine.Projects(t, map[string]string{"one/.backlog/items/001-a.md": "---\ntitle: A\n---\n"}))
	for _, path := range []string{"/icon.png", "/p/one/icon.png"} {
		if icon := machine.Request(h, "GET", "http://localhost"+path, ""); !bytes.Equal(icon.Body.Bytes(), web.Icon) {
			t.Errorf("%s = %d", path, icon.Code)
		}
	}
}
