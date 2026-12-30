package machine

// What lets these tests run on Windows: a home folder that qbs finds there, and stand-in
// programs, which are shell scripts that Windows cannot start by itself.

import (
	"errors"
	"fmt"
	"io"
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
	script := strings.TrimSuffix(self, ".exe")
	if head, err := os.ReadFile(script); err != nil || !strings.HasPrefix(string(head), "#!/bin/sh") {
		return
	}
	endWithMe()
	sh := os.Getenv(shell)
	cmd := exec.Command(sh, append([]string{script}, os.Args[1:]...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// sh finds sleep, cat and the rest beside itself. It takes its arguments as they are:
	// left to itself it reads one like .[].key as a pattern for file names, and crashes.
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(sh), "QBS_TEST_PID="+strconv.Itoa(os.Getpid()), "MSYS=noglob")
	var said strings.Builder
	cmd.Stderr = io.MultiWriter(os.Stderr, &said)
	var ended *exec.ExitError
	err = cmd.Run()
	if trace := os.Getenv("QBS_TEST_TRACE"); trace != "" && err != nil {
		if file, problem := os.OpenFile(trace, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); problem == nil {
			fmt.Fprintf(file, "%s %q with %s\n  ended: %v\n  said: %q\n", filepath.Base(script), os.Args[1:], sh, err, said.String())
			file.Close()
		}
	}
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
	if err := copyFile(program, self); err != nil {
		t.Fatal(err)
	}
	return program
}

func copyFile(to, from string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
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

// Running reports whether the program with this process id still runs.
func Running(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false // Windows finds only what runs
	}
	defer process.Release()
	return runtime.GOOS == "windows" || process.Signal(syscall.Signal(0)) == nil
}
