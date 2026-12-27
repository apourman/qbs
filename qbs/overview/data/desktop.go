package data

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Desktop is the user's desktop: that of Windows when this runs in WSL.
type Desktop struct {
	// Icon is a square PNG of 256 pixels.
	Icon []byte
}

// windowed are the browsers that show a page as an app, with --app=<address>.
// Firefox has no such thing.
var (
	windowedPrograms = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}
	windowedOnWindows = []string{"Program Files/Google/Chrome/Application/chrome.exe", "Program Files (x86)/Google/Chrome/Application/chrome.exe",
		"Users/*/AppData/Local/Google/Chrome/Application/chrome.exe",
		"Program Files (x86)/Microsoft/Edge/Application/msedge.exe", "Program Files/Microsoft/Edge/Application/msedge.exe"}
)

// browserStarts is ample time for a browser to start.
const browserStarts = 5 * time.Second

// inWSL returns the name of the WSL distribution this runs in, or "".
func inWSL() string { return os.Getenv("WSL_DISTRO_NAME") }

// Window starts the first of those browsers that is here.
func (Desktop) Window(url string) bool {
	var found []string
	drive := ""
	if runtime.GOOS == "windows" {
		drive = `C:\`
	} else if inWSL() != "" {
		drive, _ = said("wslpath", "-u", `C:\`)
	}
	if drive != "" {
		for _, pattern := range windowedOnWindows {
			at, _ := filepath.Glob(filepath.Join(drive, pattern))
			found = append(found, at...)
		}
	}
	for _, name := range windowedPrograms {
		if at, err := exec.LookPath(name); err == nil {
			found = append(found, at)
		}
	}
	for _, program := range found {
		cmd := exec.Command(program, "--app="+url)
		if cmd.Start() == nil {
			done := make(chan struct{})
			go func() {
				_ = cmd.Wait()
				close(done)
			}()
			// Windows drops the request when a qbs started from an icon ends before
			// the browser has it. One that already runs hands it on and ends; one that
			// did not stays, so waiting stops after a while.
			select {
			case <-done:
			case <-time.After(browserStarts):
			}
			return true
		}
	}
	return false
}

// readable is what no reader of an icon's command takes for more than a name: a
// Linux desktop, or Windows and then the shell of the distribution.
var readable = regexp.MustCompile(`^[\pL\pN /._~@+=:,-]+$`)

// addIcon is given everything through the environment, so nothing in it is taken
// for PowerShell. wslg.exe is WSL's own way to start a program without a terminal.
const addIcon = `$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$wslg = "$env:ProgramFiles\WSL\wslg.exe", "$env:SystemRoot\System32\wslg.exe" | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $wslg) { throw "This WSL cannot start programs from Windows. Update it with: wsl --update" }
$path = Join-Path ([Environment]::GetFolderPath("Programs")) "qbs.lnk"
$link = (New-Object -ComObject WScript.Shell).CreateShortcut($path)
$link.TargetPath = $wslg
$link.Arguments = $env:QBS_ARGUMENTS
$link.IconLocation = "$env:QBS_ICON,0"
$link.Description = "Every project's work and notes"
$link.Save()
$path`

// AddIcon adds the icon to the Windows Start menu from WSL, and to the menu of the
// desktop on Linux.
func (d Desktop) AddIcon(args ...string) (string, error) {
	program, err := os.Executable()
	if err != nil {
		return "", err
	}
	var command []string
	for _, word := range append([]string{program}, args...) {
		if !readable.MatchString(word) {
			return "", fmt.Errorf("an icon cannot open %s: only letters, numbers, spaces and /._~@+=:,- work in its name", word)
		}
		command = append(command, `"`+word+`"`)
	}
	switch {
	case inWSL() != "":
		// wslg.exe takes quotes around the distribution as part of its name.
		return "the Windows Start menu", d.addToWindows("-d " + inWSL() + ` --cd "~" --shell-type login -- ` + strings.Join(command, " "))
	case runtime.GOOS == "linux":
		return "the menu of your desktop", d.addToLinux(strings.Join(command, " "))
	}
	return "", errors.New("qbs can add an icon only on Linux and from WSL; elsewhere, qbs app --window opens the same window")
}

// addToLinux writes the two files every Linux desktop looks for.
func (d Desktop) addToLinux(command string) error {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		data = filepath.Join(home, ".local", "share")
	}
	icon := filepath.Join(data, "icons", "hicolor", "256x256", "apps", "qbs.png")
	entry := "[Desktop Entry]\nType=Application\nName=qbs\nComment=Every project's work and notes\nExec=" + command + "\nIcon=" + icon + "\nTerminal=false\nCategories=Development;\n"
	return errors.Join(write(icon, d.Icon), write(filepath.Join(data, "applications", "qbs.desktop"), []byte(entry)))
}

// write puts data in path, making its folder.
func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// addToWindows adds a shortcut that runs wslg.exe with arguments.
func (d Desktop) addToWindows(arguments string) error {
	local, err := powershell("[Console]::OutputEncoding = [Text.Encoding]::UTF8; [Environment]::GetFolderPath('LocalApplicationData')")
	if err != nil {
		return err
	}
	if local, err = said("wslpath", "-u", local); err != nil {
		return err
	}
	// Written from here, not by PowerShell: under an app from the Microsoft Store,
	// Windows hides from other programs what PowerShell writes there.
	icon := filepath.Join(local, "qbs", "qbs.ico")
	if err := write(icon, ico(d.Icon)); err != nil {
		return err
	}
	if icon, err = said("wslpath", "-w", icon); err != nil {
		return err
	}
	_, err = powershell(addIcon, "QBS_ARGUMENTS="+arguments, "QBS_ICON="+icon)
	return err
}

// ico wraps one PNG of 256 pixels, which a size of 0 stands for, as a Windows icon.
func ico(png []byte) []byte {
	var file bytes.Buffer
	_ = binary.Write(&file, binary.LittleEndian, struct {
		Reserved, Type, Count        uint16
		Width, Height, Colours, Zero uint8
		Planes, Bits                 uint16
		Size, Offset                 uint32
	}{Type: 1, Count: 1, Planes: 1, Bits: 32, Size: uint32(len(png)), Offset: 22})
	file.Write(png)
	return file.Bytes()
}

// powershell runs script in Windows with the variables in env, each name=value.
func powershell(script string, env ...string) (string, error) {
	program, err := exec.LookPath("powershell.exe")
	if err != nil {
		// Windows programs may be left off the PATH in WSL's settings.
		if program, err = said("wslpath", "-u", `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`); err != nil {
			return "", err
		}
	}
	cmd := exec.Command(program, "-NoProfile", "-NonInteractive", "-Command", script)
	share := os.Getenv("WSLENV")
	for _, variable := range env {
		name, _, _ := strings.Cut(variable, "=")
		share += ":" + name
	}
	cmd.Env = append(append(os.Environ(), env...), "WSLENV="+strings.TrimPrefix(share, ":"))
	return output(cmd)
}

func said(program string, args ...string) (string, error) {
	return output(exec.Command(program, args...))
}

// output returns what cmd prints. Its error holds the program's own words.
func output(cmd *exec.Cmd) (string, error) {
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(bytes.TrimSpace(exit.Stderr)) > 0 {
		err = fmt.Errorf("%s: %s", filepath.Base(cmd.Path), bytes.TrimSpace(exit.Stderr))
	}
	return strings.TrimSpace(string(out)), err
}
