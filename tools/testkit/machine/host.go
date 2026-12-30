package machine

// What lets these tests run on Windows: a home folder that qbs finds there, and stand-in
// programs, which are shell scripts that Windows cannot start by itself.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// shell is where Windows has sh, for the stand-ins that start from then on.
const shell = "QBS_TEST_SH"

// A stand-in on Windows is a copy of the test program, named as the script beside it with
// .exe after it. Started as one, it runs that script and ends before any test.
func init() {
	if runtime.GOOS != "windows" {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	// It is read by sh from a file, or from its own end.
	var script []string
	beside := strings.TrimSuffix(self, ".exe")
	if head, err := os.ReadFile(beside); err == nil && strings.HasPrefix(string(head), "#!/bin/sh") {
		script = []string{beside}
	} else if carried, ok := carriedBy(self); ok {
		script = []string{"-c", carried, beside}
	} else {
		return
	}
	endWithMe()
	sh := os.Getenv(shell)
	cmd := exec.Command(sh, append(script, os.Args[1:]...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// sh finds sleep, cat and the rest beside itself. It takes its arguments as they are:
	// left to itself it reads one like .[].key as a pattern for file names, and crashes.
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(sh), "QBS_TEST_PID="+strconv.Itoa(os.Getpid()), "MSYS=noglob")
	var ended *exec.ExitError
	if err := cmd.Run(); errors.As(err, &ended) {
		os.Exit(ended.ExitCode())
	} else if err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(127)
	}
	os.Exit(0)
}

// Script puts the shell script at path as a program, and returns what starts it: path, or
// on Windows the .exe beside it.
func Script(t *testing.T, path, script string) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("Windows has no sh, which the stand-in programs are written in")
	}
	t.Setenv(shell, sh)
	path = strings.TrimSuffix(path, ".exe")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program := path + ".exe"
	// A copy, not a link: Windows keeps the file of a program that runs, as the test does.
	data, err := os.ReadFile(self)
	if err == nil {
		err = os.WriteFile(program, data, 0o755)
	}
	if err != nil {
		t.Fatal(err)
	}
	return program
}

// carries stands between a program and the script at its end, in two pieces so that no test
// program has the whole in it.
var carries = "\n#!carries" + strings.Repeat("!", 8) + "\n"

const longest = 4096 // of such scripts

func carriedBy(program string) (script string, ok bool) {
	file, err := os.Open(program)
	if err != nil {
		return "", false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", false
	}
	end := make([]byte, min(longest, info.Size()))
	if _, err := file.ReadAt(end, info.Size()-int64(len(end))); err != nil {
		return "", false
	}
	_, script, ok = strings.Cut(string(end), carries)
	return script, ok
}

// Carrying returns a program that runs script wherever it is put and whatever it is named:
// the script itself, or on Windows a stand-in with the script at its end.
func Carrying(t *testing.T, script string) []byte {
	t.Helper()
	if runtime.GOOS != "windows" {
		return []byte(script)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("Windows has no sh, which the stand-in programs are written in")
	}
	t.Setenv(shell, sh)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if len(carries)+len(script) > longest {
		t.Fatal("the script is too long to carry")
	}
	return append(program, carries+script...)
}

// CloseFolder keeps this user from putting files in dir until open is called, or the test ends.
func CloseFolder(t *testing.T, dir string) (open func()) {
	t.Helper()
	change := func(closed bool) error {
		if runtime.GOOS != "windows" {
			mode := os.FileMode(0o755)
			if closed {
				mode = 0o555
			}
			return os.Chmod(dir, mode)
		}
		// Everyone, administrators too, is denied to write data, which is to add a file.
		args := []string{dir, "/remove:d", "*S-1-1-0"}
		if closed {
			args = []string{dir, "/deny", "*S-1-1-0:(WD)"}
		}
		if said, err := exec.Command("icacls", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("icacls: %w: %s", err, said)
		}
		return nil
	}
	if err := change(true); err != nil {
		t.Fatal(err)
	}
	open = func() {
		if err := change(false); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(open)
	return open
}

// Exe is name as this system names a program.
func Exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// HomeEnv is what says that home is the user's home folder: HOME, and on Windows what
// says it there, so that no test reaches the home of whoever runs it.
func HomeEnv(home string) []string {
	env := []string{"HOME=" + home}
	if runtime.GOOS == "windows" {
		env = append(env, "USERPROFILE="+home, "APPDATA="+filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"))
	}
	return env
}

// Home makes home the user's home folder for the rest of the test.
func Home(t *testing.T, home string) {
	t.Helper()
	for _, entry := range HomeEnv(home) {
		name, value, _ := strings.Cut(entry, "=")
		t.Setenv(name, value)
	}
}

// Rooted is path, written with slashes from the root, as a whole path of this system:
// Windows wants a drive before it, and \ between its names.
func Rooted(path string) string {
	return filepath.FromSlash(filepath.VolumeName(os.TempDir()) + path)
}

// Resolved is dir by the name programs say it by, which on Windows may not be the one it
// has in the environment.
func Resolved(t *testing.T, dir string) string {
	t.Helper()
	long, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return long
}

// Running reports whether the program with this process id still runs.
func Running(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false // Windows finds only what runs
	}
	defer process.Release()
	return runtime.GOOS == "windows" || process.Signal(syscall.Signal(0)) == nil
}
