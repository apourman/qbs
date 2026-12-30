package machine

// What lets these tests run on Windows: a home folder that qbs finds there, and stand-in
// programs, which are shell scripts that Windows cannot start by itself.

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// shell is where Windows has sh, for the stand-ins that start from then on.
const shell = "QBS_TEST_SH"

// waits tells a test program that it is one that only waits, as Wait starts it.
const waits = "QBS_TEST_WAITS"

func init() {
	if os.Getenv(waits) == "" {
		return
	}
	os.Stdout.WriteString("here\n")
	_, _ = io.Copy(io.Discard, os.Stdin)
	os.Exit(0)
}

// Wait starts a program that works in dir until the test ends, or end is called. It is the
// one at program, a copy of the test program, or with "" the test program itself.
func Wait(t *testing.T, program, dir string) (end func()) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(cmp.Or(program, self))
	cmd.Dir, cmd.Env = dir, append(os.Environ(), waits+"=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(out, make([]byte, len("here\n"))); err != nil {
		t.Fatal(err)
	}
	end = sync.OnceFunc(func() { in.Close(); _ = cmd.Wait() })
	t.Cleanup(end)
	return end
}

// Link makes at a link to the folder dir: on Windows a junction, which anyone may make.
func Link(t *testing.T, dir, at string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, dir).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v\n%s", err, out)
		}
		return
	}
	Symlink(t, dir, at)
}

// Symlink makes at a symbolic link to path. Windows lets only some users.
func Symlink(t *testing.T, path, at string) {
	t.Helper()
	err := os.Symlink(path, at)
	if err != nil && runtime.GOOS == "windows" {
		t.Skip("no symbolic links here:", err)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// Age makes everything in dir look untouched for four days, its links too.
func Age(t *testing.T, dir string) {
	t.Helper()
	old := time.Now().Add(-4 * 24 * time.Hour)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0:
			return touchLink(path, old)
		}
		return os.Chtimes(path, old, old)
	})
	if err != nil {
		t.Fatal(err)
	}
}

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
	// The script is that file, or at the end of this one.
	var script []string
	written := ""
	beside := strings.TrimSuffix(self, ".exe")
	if head, err := os.ReadFile(beside); err == nil && strings.HasPrefix(string(head), "#!/bin/sh") {
		script = []string{beside}
	} else if carried, ok := carriedBy(self); ok {
		file, err := os.CreateTemp("", "carried-")
		if err == nil {
			_, err = file.WriteString(carried)
			err = errors.Join(err, file.Close())
		}
		if err != nil {
			os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(127)
		}
		script, written = []string{file.Name()}, file.Name()
	} else {
		return
	}
	EndWithMe()
	sh := os.Getenv(shell)
	cmd := exec.Command(sh, append(script, os.Args[1:]...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// sh finds sleep, cat and the rest beside itself. It takes its arguments as they are:
	// left to itself it reads one like .[].key as a pattern for file names, and crashes.
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(sh), "QBS_TEST_PID="+strconv.Itoa(os.Getpid()), "MSYS=noglob")
	err = cmd.Run()
	if written != "" {
		_ = os.Remove(written)
	}
	var ended *exec.ExitError
	if errors.As(err, &ended) {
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
		// Everyone, administrators too, is denied to write data, which is to add a file, and to
		// append, which is to add a folder.
		args := []string{dir, "/remove:d", "*S-1-1-0"}
		if closed {
			args = []string{dir, "/deny", "*S-1-1-0:(WD,AD)"}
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
