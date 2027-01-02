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
	// Notices are the licences of what qbs's own window is built from.
	Notices []byte
	// Licence is qbs's own, which its installation on Windows holds.
	Licence []byte
}

// These browsers show a page as an app, with --app=<address>. Firefox has no such thing.
const chrome, edge = "Google/Chrome/Application/chrome.exe", "Microsoft/Edge/Application/msedge.exe"

var windowed = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}

// windowStarts is ample time for a browser, or qbs's own window, to start.
const windowStarts = 5 * time.Second

// Window starts the first of those browsers that is here.
func (Desktop) Window(url string) bool {
	found := windowedOnWindows()
	for _, name := range windowed {
		if at, err := exec.LookPath(name); err == nil {
			found = append(found, at)
		}
	}
	for _, program := range found {
		if started(program, "--app="+url) {
			return true
		}
	}
	return false
}

// started starts program, which shows a window, and reports whether it could.
func started(program string, args ...string) bool {
	cmd := exec.Command(program, args...)
	if cmd.Start() != nil {
		return false
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	// Windows drops the request when a qbs started from an icon ends before the program
	// has it. One that already runs hands it on and ends; one that did not stays, so
	// waiting stops after a while.
	select {
	case <-done:
	case <-time.After(windowStarts):
	}
	return true
}

// windowedOnWindows returns where those browsers are in Windows, when this runs there or
// in WSL.
func windowedOnWindows() []string {
	var found []string
	drive := `C:\`
	if runtime.GOOS != "windows" {
		if os.Getenv("WSL_DISTRO_NAME") == "" {
			return nil
		}
		var err error
		if drive, err = said("wslpath", "-u", drive); err != nil {
			return nil
		}
	}
	look := func(folder, program string) {
		at := filepath.Join(folder, program)
		if _, err := os.Stat(at); err == nil {
			found = append(found, at)
		}
	}
	look(filepath.Join(drive, "Program Files"), chrome)
	look(filepath.Join(drive, "Program Files (x86)"), chrome)
	if len(found) == 0 {
		// Chrome can be installed for one user. Only this user's counts: in their own
		// folder, another could put any program there.
		if local, err := localAppData(); err == nil {
			look(local, chrome)
		}
	}
	look(filepath.Join(drive, "Program Files (x86)"), edge)
	look(filepath.Join(drive, "Program Files"), edge)
	return found
}

// localAppData returns the folder where Windows keeps this user's own programs.
func localAppData() (string, error) {
	if runtime.GOOS == "windows" {
		return os.UserCacheDir()
	}
	local, err := powershell("[Console]::OutputEncoding = [Text.Encoding]::UTF8; [Environment]::GetFolderPath('LocalApplicationData')")
	if err != nil {
		return "", err
	}
	if local, err = said("wslpath", "-u", local); err == nil && !filepath.IsAbs(local) {
		err = errors.New("Windows did not say where it keeps this user's programs")
	}
	return local, err
}

// readable is what no reader of an icon's command takes for more than a name: a
// Linux desktop, or Windows and then the shell of the distribution.
var readable = regexp.MustCompile(`^[\pL\pN /._~@+=:,-]+$`)

// addIcon is given everything through the environment, so nothing in it is taken
// for PowerShell. Without a program for Windows, the icon starts one in WSL: wslg.exe is
// WSL's own way to do that without a terminal. CreateShortcut keeps what a shortcut that is
// there had, so the window's style is set every time.
const addIcon = `$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$program = $env:QBS_PROGRAM
if (-not $program) { $program = "$env:ProgramFiles\WSL\wslg.exe", "$env:SystemRoot\System32\wslg.exe" | Where-Object { Test-Path $_ } | Select-Object -First 1 }
if (-not $program) { throw "This WSL cannot start programs from Windows. Update it with: wsl --update" }
$name = "qbs"
if ($env:QBS_NAME) { $name = $env:QBS_NAME }
$path = Join-Path ([Environment]::GetFolderPath("Programs")) "$name.lnk"
$link = (New-Object -ComObject WScript.Shell).CreateShortcut($path)
$link.TargetPath = $program
$link.Arguments = $env:QBS_ARGUMENTS
$link.IconLocation = "$env:QBS_ICON,0"
$link.Description = "Every project's work and notes"
$link.WindowStyle = 1
if ($env:QBS_STYLE) { $link.WindowStyle = [int]$env:QBS_STYLE }
$link.Save()
$path`

// tell takes the message from the environment too. 4144 is a warning sign, above every
// other window.
const tell = `$null = (New-Object -ComObject WScript.Shell).Popup($env:QBS_MESSAGE, 0, "qbs", 4144)`

// Tell shows message in a box of Windows.
func (Desktop) Tell(message string) error {
	_, err := powershell(tell, "QBS_MESSAGE="+message)
	return err
}

// AddIcon adds the icon to the Windows Start menu from WSL, and to the menu of the
// desktop on Linux.
func (d Desktop) AddIcon(args ...string) (string, error) {
	command, err := iconCommand(args...)
	if err != nil {
		return "", err
	}
	switch distro := os.Getenv("WSL_DISTRO_NAME"); {
	case distro != "":
		// wslg.exe takes quotes around the distribution as part of its name.
		return startMenu, d.addToWindows("", "-d "+distro+` --cd "~" --shell-type login -- `+command)
	case runtime.GOOS == "linux":
		return "the menu of your desktop", d.addToLinux(command)
	}
	return "", errors.New("qbs can add an icon only on Linux and from WSL; elsewhere, qbs app --window opens the same window")
}

// iconCommand is this program and args as an icon starts them, each in quotes.
func iconCommand(args ...string) (string, error) {
	program, err := os.Executable()
	if err != nil {
		return "", err
	}
	return quoted(append([]string{program}, args...))
}

// quoted is words as the command of an icon, each in quotes.
func quoted(words []string) (string, error) {
	var command []string
	for _, word := range words {
		if !readable.MatchString(word) {
			return "", fmt.Errorf("an icon cannot open %s: only letters, numbers, spaces and /._~@+=:,- work in its name", word)
		}
		command = append(command, `"`+word+`"`)
	}
	return strings.Join(command, " "), nil
}

// addToLinux writes the two files every Linux desktop looks for.
func (d Desktop) addToLinux(command string) error {
	data, err := dataHome()
	if err != nil {
		return err
	}
	entryFile, icon := linuxIcon(data)
	entry := "[Desktop Entry]\nType=Application\nName=qbs\nComment=Every project's work and notes\nExec=" + command + "\nIcon=" + icon + "\nTerminal=false\nCategories=Development;\n"
	return errors.Join(write(icon, d.Icon), write(entryFile, []byte(entry)))
}

// dataHome is where a Linux user's programs keep what is not their settings.
func dataHome() (string, error) {
	if data := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) {
		return data, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share"), err
}

// linuxIcon names the two files of the icon in data: its entry and its picture.
func linuxIcon(data string) (entry, picture string) {
	return filepath.Join(data, "applications", "qbs.desktop"), filepath.Join(data, "icons", "hicolor", "256x256", "apps", "qbs.png")
}

// write puts data in path, making its folder.
func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// startMenu is where addToWindows adds its shortcut.
const startMenu = "the Windows Start menu"

// addToWindows adds a shortcut that runs program, a path in Windows, or wslg.exe when it is
// "", with arguments.
func (d Desktop) addToWindows(program, arguments string) error {
	local, err := localAppData()
	if err != nil {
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
	_, err = powershell(addIcon, "QBS_PROGRAM="+program, "QBS_ARGUMENTS="+arguments, "QBS_ICON="+icon)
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
