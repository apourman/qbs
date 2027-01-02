package data

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// Installation keeps qbs in Windows, in folders of this user's own, for which Windows asks
// no administrator. It changes the Start menu, the PATH and running programs by PowerShell,
// which gets every value through the environment.
type Installation struct {
	// Name is that of qbs's folder and icon: "qbs", unless a test built this qbs.
	Name string
	// Desktop has the icon's picture and the licences.
	Desktop Desktop
	// Settings is the folder of this user's own settings of qbs.
	Settings string
	// NotesFolder says where the user's notes are.
	NotesFolder func() string
}

// Notes implements domain.Installation.
func (i Installation) Notes() string { return i.NotesFolder() }

func (i Installation) folder() (string, error) {
	local, err := os.UserCacheDir() // %LocalAppData%
	return filepath.Join(local, "Programs", i.Name), err
}

// in returns where the file called name is in the folder.
func (i Installation) in(name string) (string, error) {
	folder, err := i.folder()
	return filepath.Join(folder, name), err
}

// Find looks for the folder, and for its entry on the PATH.
func (i Installation) Find() (string, bool, error) {
	folder, err := i.folder()
	if err != nil {
		return "", false, err
	}
	path, err := userPath()
	if err != nil {
		return "", false, err
	}
	_, err = os.Stat(folder)
	return folder, err == nil || path.Has(folder), nil
}

const readIcon = `$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$path = Join-Path ([Environment]::GetFolderPath("Programs")) "$env:QBS_NAME.lnk"
if (Test-Path -LiteralPath $path) {
  $link = (New-Object -ComObject WScript.Shell).CreateShortcut($path)
  [Console]::Out.Write("found" + [char]10 + $link.TargetPath + [char]10 + $link.Arguments)
}`

// Icon reads the shortcut of the Start menu.
func (i Installation) Icon() (overview.Icon, bool, error) { return iconCalled(i.Name) }

func iconCalled(name string) (overview.Icon, bool, error) {
	said, err := powershell(readIcon, "QBS_NAME="+name)
	words := strings.SplitN(said, "\n", 3)
	if err != nil || words[0] != "found" {
		return overview.Icon{}, false, err
	}
	words = append(words, "", "") // an end that is empty was trimmed away
	return overview.Icon{Target: words[1], Arguments: words[2]}, true, nil
}

// appEntry is the entry in Windows's list of installed apps, in this user's own part of the
// registry. It names no version: an update replaces qbs and leaves the entry.
const appEntry = `$ErrorActionPreference = "Stop"
$key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey("Software\Microsoft\Windows\CurrentVersion\Uninstall\$env:QBS_NAME")
$key.SetValue("DisplayName", $env:QBS_NAME)
$key.SetValue("Publisher", "qbs")
$key.SetValue("InstallLocation", $env:QBS_FOLDER)
$key.SetValue("DisplayIcon", "$env:QBS_FOLDER\qbs.ico")
$key.SetValue("UninstallString", '"' + "$env:QBS_FOLDER\qbs.exe" + '" uninstall --ask')
$key.SetValue("NoModify", 1, "DWord")
$key.SetValue("NoRepair", 1, "DWord")`

const removeAppEntry = `$ErrorActionPreference = "Stop"
[Microsoft.Win32.Registry]::CurrentUser.DeleteSubKeyTree("Software\Microsoft\Windows\CurrentVersion\Uninstall\$env:QBS_NAME", $false)`

// PutLinux puts the qbs for Linux of release version beside this one, in place of any other.
func (i Installation) PutLinux(archive []byte, version string) error {
	program, err := shared.FromTar(archive, "qbs")
	if err != nil {
		return err
	}
	name, err := i.in("qbs-linux-" + version)
	if err != nil {
		return err
	}
	older, _ := filepath.Glob(filepath.Join(filepath.Dir(name), "qbs-linux-*"))
	for _, one := range older {
		_ = os.Remove(one)
	}
	return shared.PutProgram(program, name, 0o755, nil)
}

const startProgram = `$ErrorActionPreference = "Stop"
Start-Process -FilePath $env:QBS_PROGRAM -ArgumentList $env:QBS_ARGUMENTS -WorkingDirectory $env:USERPROFILE -WindowStyle $env:QBS_STYLE`

// Open implements domain.Installation. What it starts is not a child of this program's
// terminal, so it goes on when that closes.
func (i Installation) Open(projects string) error {
	window, err := i.in("qbs-window.exe")
	if err != nil {
		return err
	}
	// The first start of a new user has no folder of projects yet.
	if err := os.MkdirAll(projects, 0o755); err != nil {
		return err
	}
	program, arguments, shows := window, asArgument(projects), "Normal"
	if _, err := os.Stat(window); errors.Is(err, fs.ErrNotExist) {
		if program, err = i.in("qbs.exe"); err != nil {
			return err
		}
		arguments, shows = `"app" "--from-icon" `+arguments, "Minimized"
	}
	_, err = powershell(startProgram, "QBS_PROGRAM="+program, "QBS_ARGUMENTS="+arguments, "QBS_STYLE="+shows)
	return err
}

// Put copies this program into the folder, unless it runs from there, adds the folder to the
// PATH and enters qbs in the list of installed apps.
func (i Installation) Put() (string, error) {
	folder, err := i.folder()
	if err != nil {
		return "", err
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	program := filepath.Join(folder, "qbs.exe")
	if !sameFile(self, program) {
		whole, err := os.ReadFile(self)
		if err != nil {
			return "", err
		}
		if err := shared.PutProgram(whole, program, 0o755, nil); err != nil {
			return "", err
		}
	}
	// The licences go where qbs goes, with or without its window.
	if err := errors.Join(write(filepath.Join(folder, "THIRD_PARTY_NOTICES.md"), i.Desktop.Notices), write(filepath.Join(folder, "LICENSE"), i.Desktop.Licence)); err != nil {
		return "", err
	}
	if _, err := powershell(appEntry, "QBS_NAME="+i.Name, "QBS_FOLDER="+folder); err != nil {
		return "", err
	}
	path, err := userPath()
	if err != nil {
		return "", err
	}
	return folder, setUserPath(path, path.With(folder))
}

// PutWindow installs the window beside qbs, with its licences.
func (i Installation) PutWindow(program []byte, version string) error {
	window, err := i.in("qbs-window.exe")
	if err != nil {
		return err
	}
	// Without its note the window counts as older, which only asks for another run.
	_, err = i.Desktop.putWindow(window, program, version)
	return err
}

// AddWindowIcon points the icon at the window, which starts the qbs beside it.
func (i Installation) AddWindowIcon(projects string) error {
	window, err := i.in("qbs-window.exe")
	if err != nil {
		return err
	}
	return i.addIcon(window, asArgument(projects), normalWindow)
}

// AddBrowserIcon points the icon at qbs itself. It is a program for a terminal, whose
// window the icon keeps minimised.
func (i Installation) AddBrowserIcon(args ...string) error {
	program, err := i.in("qbs.exe")
	if err != nil {
		return err
	}
	words := make([]string, len(args))
	for n, word := range args {
		words[n] = asArgument(word)
	}
	return i.addIcon(program, strings.Join(words, " "), minimisedWindow)
}

// How a shortcut shows its program's window.
const normalWindow, minimisedWindow = "1", "7"

func (i Installation) addIcon(program, arguments, shows string) error {
	icon, err := i.in("qbs.ico")
	if err != nil {
		return err
	}
	if err := write(icon, ico(i.Desktop.Icon)); err != nil {
		return err
	}
	_, err = powershell(addIcon, "QBS_NAME="+i.Name, "QBS_PROGRAM="+program, "QBS_ARGUMENTS="+arguments, "QBS_ICON="+icon, "QBS_STYLE="+shows)
	return err
}

// asArgument quotes one word of a Windows command line. No path holds a quote there, but
// backslashes before the closing one would be taken to guard it.
func asArgument(word string) string {
	ends := len(word) - len(strings.TrimRight(word, `\`))
	return `"` + word + strings.Repeat(`\`, ends) + `"`
}

const removeIcon = `$ErrorActionPreference = "Stop"
$path = Join-Path ([Environment]::GetFolderPath("Programs")) "$env:QBS_NAME.lnk"
if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path }`

// stopPrograms ends every program that runs from the folder, but not the one that asks, or
// the one that started it and waits for it.
const stopPrograms = `$ErrorActionPreference = "Stop"
$folder = $env:QBS_FOLDER + "\"
Get-Process | Where-Object { $_.Id -ne $env:QBS_SELF -and $_.Id -ne $env:QBS_PARENT -and $_.Path -and $_.Path.StartsWith($folder, "OrdinalIgnoreCase") } |
  ForEach-Object { Stop-Process -InputObject $_ -Force; $null = $_.WaitForExit(10000) }`

// removeLater starts a PowerShell of its own, which deletes the program that asks once it
// has ended, since Windows keeps the file of a program that runs.
const removeLater = `$ErrorActionPreference = "Stop"
Start-Process powershell.exe -WindowStyle Hidden -ArgumentList '-NoProfile -NonInteractive -Command "Invoke-Expression $env:QBS_LATER"'`

const later = `Wait-Process -Id $env:QBS_SELF -ErrorAction SilentlyContinue
foreach ($try in 1..50) {
  Remove-Item -LiteralPath $env:QBS_FILE -Force -ErrorAction SilentlyContinue
  if (-not (Test-Path -LiteralPath $env:QBS_FILE)) { break }
  Start-Sleep -Milliseconds 200
}
if (-not (Get-ChildItem -LiteralPath $env:QBS_FOLDER -Force)) { Remove-Item -LiteralPath $env:QBS_FOLDER }`

// Remove deletes only what qbs put in the folder, so a file of the user's own keeps it.
func (i Installation) Remove(icon bool) error {
	folder, err := i.folder()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	pid := "QBS_SELF=" + strconv.Itoa(os.Getpid())
	if _, err := powershell(stopPrograms, "QBS_FOLDER="+folder, pid, "QBS_PARENT="+strconv.Itoa(os.Getppid())); err != nil {
		return err
	}
	if icon {
		if _, err := powershell(removeIcon, "QBS_NAME="+i.Name); err != nil {
			return err
		}
	}
	path, err := userPath()
	if err != nil {
		return err
	}
	if err := setUserPath(path, path.Without(folder)); err != nil {
		return err
	}
	program := filepath.Join(folder, "qbs.exe")
	runsThere := sameFile(self, program)
	files := []string{"qbs-window.exe", "qbs-window.version", "qbs.ico", "THIRD_PARTY_NOTICES.md", "LICENSE"}
	for n, name := range files {
		files[n] = filepath.Join(folder, name)
	}
	// No name of a Windows user holds what Glob would take for a pattern.
	for _, pattern := range []string{"qbs-*.old", "qbs-*.new", "qbs-*.new.exe", "qbs-linux-*"} {
		found, _ := filepath.Glob(filepath.Join(folder, pattern))
		files = append(files, found...)
	}
	if !runsThere {
		files = append(files, program)
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := errors.Join(removeWindowData(), os.RemoveAll(i.Settings)); err != nil {
		return err
	}
	if _, err := powershell(removeAppEntry, "QBS_NAME="+i.Name); err != nil {
		return err
	}
	if !runsThere {
		_ = os.Remove(folder) // it stays when something else is in it
		return nil
	}
	_, err = powershell(removeLater, "QBS_LATER="+later, "QBS_FOLDER="+folder, "QBS_FILE="+program, pid)
	return err
}

// removeWindowData deletes what qbs's windows kept, unless the window of a qbs in WSL is
// installed, which keeps its own in the same place.
func removeWindowData() error {
	window, err := ownWindow()
	if err != nil {
		return err
	}
	if _, err := os.Stat(window); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	folder := filepath.Dir(window)
	// The web view of a window that was just closed holds its files for a moment.
	for try := 0; ; try++ {
		if err = os.RemoveAll(filepath.Join(folder, "webview")); err == nil || try == 50 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	_ = os.Remove(folder) // it stays when something else is in it
	return err
}

func sameFile(one, other string) bool {
	first, err := os.Stat(one)
	if err != nil {
		return false
	}
	second, err := os.Stat(other)
	return err == nil && os.SameFile(first, second)
}

// The brackets keep what stands at either end of the PATH through the trimming.
const readPath = `$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey("Environment")
[Console]::Out.Write("[" + $key.GetValue("Path", "", "DoNotExpandEnvironmentNames") + "]")`

// writePath keeps the value's kind, so that what names a variable goes on being expanded.
// Setting a variable that is not there tells the programs that run to read them again.
const writePath = `$ErrorActionPreference = "Stop"
$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey("Environment", $true)
$kind = "ExpandString"
if ($null -ne $key.GetValue("Path")) { $kind = $key.GetValueKind("Path") }
if ($env:QBS_PATH) { $key.SetValue("Path", $env:QBS_PATH, $kind) } else { $key.DeleteValue("Path", $false) }
[Environment]::SetEnvironmentVariable("QBS_PATH_CHANGED", $null, "User")`

// userPath reads this user's PATH as the registry has it, which is where Windows reads it
// at sign-in.
func userPath() (overview.SearchPath, error) {
	said, err := powershell(readPath)
	return overview.SearchPath(strings.TrimSuffix(strings.TrimPrefix(said, "["), "]")), err
}

// setUserPath writes now, unless it is what was there.
func setUserPath(was, now overview.SearchPath) error {
	if was == now {
		return nil
	}
	_, err := powershell(writePath, "QBS_PATH="+string(now))
	return err
}
