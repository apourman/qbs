package qbs_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// TestTheInstaller opens the download as a person does and presses its boxes, then updates
// and removes what it installed. It uses the Start menu, the registry and the certificates of
// this Windows account, so it runs only on GitHub's Windows machine, over what GoReleaser built
// (installer.yml). QBS_INSTALLER is the folder with those files, and QBS_SHOTS gets pictures.
func TestTheInstaller(t *testing.T) {
	built := os.Getenv("QBS_INSTALLER")
	if built == "" || os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("it installs qbs for this Windows account, so it runs on GitHub's Windows machine only")
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(built, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	said, err := os.ReadFile("../../../../VERSION")
	if err != nil {
		t.Fatal(err)
	}
	version := strings.TrimSpace(string(said))
	setup := "qbs-setup_" + version + "_windows_amd64.exe"
	window := "qbs-window_" + version + "_windows_amd64.exe"
	linux := "qbs_" + version + "_linux_amd64.tar.gz"

	// GitHub is a stand-in that holds these files, trusted through Windows's own certificates.
	github := machine.Releases(t, version, map[string]string{window: read(window), linux: read(linux), "SHA256SUMS": read("SHA256SUMS")})
	const trust = `$ErrorActionPreference = "Stop"
$store = New-Object Security.Cryptography.X509Certificates.X509Store "Root", "LocalMachine"
$store.Open("ReadWrite")
$store.Add((New-Object Security.Cryptography.X509Certificates.X509Certificate2 $env:SSL_CERT_FILE))
$store.Close()`
	if said, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", trust).CombinedOutput(); err != nil {
		t.Fatalf("trusting the stand-in: %v\n%s", err, said)
	}

	home := os.Getenv("USERPROFILE")
	folder := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "qbs")
	shortcut := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\qbs.lnk`)
	const entry = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\qbs`
	registry := func(key, value string) string {
		said, err := exec.Command("reg", "query", key, "/v", value).Output()
		if err != nil {
			return ""
		}
		_, data, _ := strings.Cut(string(said), "_SZ")
		return strings.TrimSpace(data)
	}

	// The runner's own terminal would be in every picture.
	minimise("CASCADIA_HOSTING_WINDOW_CLASS")
	// The runner may have a box of its own up, about its paging file.
	if found, _, _ := findWindow.Call(utf16("#32770"), utf16("System Properties")); found != 0 {
		sendMessage.Call(found, 0x0010, 0, 0) // WM_CLOSE
	}

	// Opened as from Explorer: no argument, in a terminal of its own.
	download := filepath.Join(t.TempDir(), setup)
	if err := os.WriteFile(download, []byte(read(setup)), 0o755); err != nil {
		t.Fatal(err)
	}
	opened := start(t, `$p = Start-Process -FilePath $env:QBS_OPEN -PassThru`+waited, "QBS_OPEN="+download)
	question := box(t, opened, "1-install-question")
	if !strings.Contains(question.says, "Install qbs for your Windows account?") || !strings.Contains(question.says, filepath.Join(home, "Projects")) {
		t.Errorf("it asks %q", question.says)
	}
	noTerminal(t, "at the question")
	github.Halfway = func(name string) {
		if name == window {
			time.Sleep(8 * time.Second) // for a picture of the progress box
		}
	}
	question.press()
	progress(t, "Installing qbs", "2-installing")
	ends(t, opened, "setup")
	github.Halfway = nil

	for _, name := range []string{"qbs.exe", "qbs-window.exe", "qbs-linux-" + version, "qbs.ico", "THIRD_PARTY_NOTICES.md", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(shortcut); err != nil {
		t.Error(err)
	}
	remove := registry(entry, "UninstallString")
	if !strings.Contains(remove, "uninstall --ask") {
		t.Errorf("the list of installed apps removes it with %q", remove)
	}
	if path := registry(`HKCU\Environment`, "Path"); !strings.Contains(path, folder) {
		t.Errorf("the PATH is %q", path)
	}
	// It opened by itself: its window, and the qbs beside it that the window starts.
	running := func() {
		t.Helper()
		const count = `@(Get-Process qbs, qbs-window -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$env:QBS_FOLDER\*" }).Count`
		var got string
		for since := time.Now(); time.Since(since) < machine.Patience; time.Sleep(time.Second) {
			cmd := exec.Command("powershell", "-NoProfile", "-Command", count)
			cmd.Env = append(os.Environ(), "QBS_FOLDER="+folder)
			said, _ := cmd.Output()
			if got = strings.TrimSpace(string(said)); got == "2" {
				return
			}
		}
		t.Errorf("%s programs of qbs run, want the window and qbs", got)
	}
	running()
	time.Sleep(8 * time.Second) // the page in the window
	noTerminal(t, "once installed")
	shot(t, "3-opened")
	keys(vkWin)
	time.Sleep(3 * time.Second)
	for _, letter := range "QBS" {
		keys(uintptr(letter))
	}
	time.Sleep(3 * time.Second)
	shot(t, "4-start-menu")
	keys(vkEscape)
	keys(vkEscape)

	installed := func(version string) {
		t.Helper()
		said, err := exec.Command(filepath.Join(folder, "qbs.exe"), "--version").Output()
		if err != nil || string(said) != "qbs "+version+"\n" {
			t.Errorf("qbs --version says %q, %v, want %s", said, err, version)
		}
	}
	installed(version)

	// The update, from a release that came out since.
	const newer = "99.0.0"
	program := filepath.Join(t.TempDir(), "qbs.exe")
	compile := exec.Command("go", "build", "-ldflags", "-X main.version="+newer, "-o", program, "../../../cmd/qbs")
	compile.Env = append(os.Environ(), "HTTPS_PROXY=", "SSL_CERT_FILE=")
	if said, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, said)
	}
	var archive bytes.Buffer
	packed := zip.NewWriter(&archive)
	file, err := packed.Create("qbs.exe")
	if err != nil {
		t.Fatal(err)
	}
	whole, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(whole); err != nil {
		t.Fatal(err)
	}
	if err := packed.Close(); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"qbs_" + newer + "_windows_amd64.zip": archive.String(), "qbs-window_" + newer + "_windows_amd64.exe": read(window)}
	files["SHA256SUMS"] = sums(files)
	github.Version, github.Files = newer, files
	if said, err := exec.Command(filepath.Join(folder, "qbs.exe"), "update").CombinedOutput(); err != nil {
		t.Errorf("qbs update: %v\n%s", err, said)
	}
	installed(newer)

	// Removing it as the list of installed apps does.
	_ = exec.Command("control", "appwiz.cpl").Run() // it ends with 1 although it opens
	time.Sleep(8 * time.Second)
	keys(vkEnd) // qbs is near the end of the list
	time.Sleep(time.Second)
	shot(t, "5-installed-apps")
	keys(vkAlt, vkF4)
	kept := filepath.Join(home, "Projects", "mine.txt")
	if err := os.WriteFile(kept, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	removing := start(t, `$p = Start-Process -FilePath $env:QBS_OPEN -ArgumentList 'uninstall --ask' -PassThru`+waited,
		"QBS_OPEN="+filepath.Join(folder, "qbs.exe"))
	question = box(t, removing, "6-remove-question")
	noTerminal(t, "at the question to remove")
	if !strings.Contains(question.says, "Remove qbs from this computer?") {
		t.Errorf("it asks %q", question.says)
	}
	question.press()
	progress(t, "Removing qbs", "7-removing")
	done := box(t, removing, "8-removed")
	noTerminal(t, "once removed")
	for _, want := range []string{"Took qbs away", "Projects: " + filepath.Join(home, "Projects"), "Notes: " + home} {
		if !strings.Contains(done.says, want) {
			t.Errorf("it says %q, want %q", done.says, want)
		}
	}
	done.press()
	ends(t, removing, "uninstall")

	gone := func(path string) {
		t.Helper()
		var err error
		for since := time.Now(); time.Since(since) < machine.Patience; time.Sleep(200 * time.Millisecond) {
			if _, err = os.Stat(path); errors.Is(err, fs.ErrNotExist) {
				return
			}
		}
		t.Errorf("%s is still there: %v", path, err)
	}
	gone(folder)
	gone(shortcut)
	if left := registry(entry, "UninstallString"); left != "" {
		t.Errorf("the list of installed apps still has %q", left)
	}
	if path := registry(`HKCU\Environment`, "Path"); strings.Contains(path, folder) {
		t.Errorf("the PATH is %q", path)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Error(err)
	}
}

// waited ends a script with the exit code of what it started, $p. Start-Process -Wait would
// wait for what that one opened too, and qbs goes on. The handle has to be read while it runs.
const waited = `; $null = $p.Handle; $p.WaitForExit(); exit $p.ExitCode`

// start runs a script of PowerShell with env, and returns what will say how it ended.
func start(t *testing.T, script, env string) <-chan error {
	t.Helper()
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), env)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	return ended
}

func ends(t *testing.T, ended <-chan error, what string) {
	t.Helper()
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(3 * machine.Patience): // it downloads, and unpacks
		shot(t, what+"-hangs")
		if found := findBox(); found != 0 {
			t.Fatalf("%s waits at a box: %q", what, textOf(found))
		}
		t.Fatalf("%s does not end", what)
	}
}

var (
	user32       = syscall.NewLazyDLL("user32.dll")
	findWindow   = user32.NewProc("FindWindowW")
	findWindowEx = user32.NewProc("FindWindowExW")
	windowText   = user32.NewProc("GetWindowTextW")
	sendMessage  = user32.NewProc("SendMessageW")
	keyboard     = user32.NewProc("keybd_event")
	showWindow   = user32.NewProc("ShowWindow")
	isVisible    = user32.NewProc("IsWindowVisible")
	isMinimised  = user32.NewProc("IsIconic")
)

const vkWin, vkEscape, vkEnd, vkAlt, vkF4 = 0x5B, 0x1B, 0x23, 0x12, 0x73

// keys presses them together.
func keys(together ...uintptr) {
	for _, key := range together {
		keyboard.Call(key, 0, 0, 0)
	}
	for _, key := range slices.Backward(together) {
		keyboard.Call(key, 0, 2, 0) // released
	}
	time.Sleep(100 * time.Millisecond)
}

// minimise minimises every window of class.
func minimise(class string) {
	for window := uintptr(0); ; {
		if window, _, _ = findWindowEx.Call(0, window, utf16(class), 0); window == 0 {
			return
		}
		showWindow.Call(window, 6) // SW_MINIMIZE
	}
}

func utf16(text string) uintptr {
	at, _ := syscall.UTF16PtrFromString(text)
	return uintptr(unsafe.Pointer(at))
}

// progress waits for the progress box of title, and takes a picture of it.
func progress(t *testing.T, title, picture string) {
	t.Helper()
	for since := time.Now(); time.Since(since) < machine.Patience; time.Sleep(100 * time.Millisecond) {
		if found, _, _ := findWindow.Call(utf16("#32770"), utf16(title)); found != 0 {
			time.Sleep(2 * time.Second) // it is drawn, and filled
			noTerminal(t, "at "+title)
			shot(t, picture)
			return
		}
	}
	shot(t, picture+"-missing")
	t.Errorf("no progress box %q", title)
}

// noTerminal fails when a window of a terminal is on the screen: Windows Terminal's or the
// older console's.
func noTerminal(t *testing.T, when string) {
	t.Helper()
	for _, class := range []string{"CASCADIA_HOSTING_WINDOW_CLASS", "ConsoleWindowClass"} {
		for window := uintptr(0); ; {
			if window, _, _ = findWindowEx.Call(0, window, utf16(class), 0); window == 0 {
				break
			}
			visible, _, _ := isVisible.Call(window)
			minimised, _, _ := isMinimised.Call(window)
			if visible != 0 && minimised == 0 {
				shot(t, "terminal")
				t.Errorf("a terminal shows %s", when)
			}
		}
	}
}

// findBox returns the message box of qbs that is on the screen, or 0.
func findBox() uintptr {
	found, _, _ := findWindow.Call(utf16("#32770"), utf16("qbs"))
	return found
}

// textOf returns the words in a message box.
func textOf(box uintptr) string {
	var said []string
	for child := uintptr(0); ; {
		if child, _, _ = findWindowEx.Call(box, child, utf16("Static"), 0); child == 0 {
			return strings.Join(said, "")
		}
		var text [4096]uint16
		windowText.Call(child, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
		said = append(said, syscall.UTF16ToString(text[:]))
	}
}

type shownBox struct {
	says  string
	press func()
}

// box waits for the message box of a program that runs, takes a picture of it and returns
// what it says. press clicks its first button, which is Yes or OK.
func box(t *testing.T, ended <-chan error, picture string) shownBox {
	t.Helper()
	for since := time.Now(); time.Since(since) < 3*machine.Patience; time.Sleep(200 * time.Millisecond) {
		select {
		case err := <-ended:
			t.Fatalf("it ended without the box for %s: %v", picture, err)
		default:
		}
		found := findBox()
		if found == 0 {
			continue
		}
		time.Sleep(time.Second) // it is drawn
		shot(t, picture)
		return shownBox{says: textOf(found), press: func() {
			button, _, _ := findWindowEx.Call(found, 0, utf16("Button"), 0)
			sendMessage.Call(button, 0x00F5, 0, 0) // BM_CLICK
			for findBox() == found {
				time.Sleep(100 * time.Millisecond)
			}
		}}
	}
	shot(t, picture+"-missing")
	t.Fatalf("no box for %s", picture)
	return shownBox{}
}

// shot writes a picture of the screen into QBS_SHOTS.
func shot(t *testing.T, name string) {
	t.Helper()
	folder := os.Getenv("QBS_SHOTS")
	if folder == "" {
		return
	}
	const take = `Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$area = [Windows.Forms.Screen]::PrimaryScreen.Bounds
$picture = New-Object Drawing.Bitmap $area.Width, $area.Height
[Drawing.Graphics]::FromImage($picture).CopyFromScreen(0, 0, 0, 0, $picture.Size)
$picture.Save($env:QBS_SHOT)`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", take)
	cmd.Env = append(os.Environ(), "QBS_SHOT="+filepath.Join(folder, name+".png"))
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Logf("no picture %s: %v\n%s", name, err, said)
	}
}
