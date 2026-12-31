package data_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/apourman/qbs/core/shared/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func filesIn(t *testing.T, dir string) (names []string) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		names = append(names, file.Name())
	}
	return names
}

// An update that is cut off at any moment leaves a program that starts, so there must be none
// at which the path has no program, or half of one.
func TestARunningProgramIsReplacedWithoutAMomentWithoutOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, machine.Exe("qbs"))
	waits := machine.Carrying(t, "#!/bin/sh\necho runs\nread nothing\n")
	if err := data.PutProgram(waits, path, 0o755, nil); err != nil {
		t.Fatal(err)
	}
	running := exec.Command(path)
	in, err := running.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := running.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = running.Process.Kill() })
	if _, err := io.ReadAtLeast(out, make([]byte, 16), 4); err != nil {
		t.Fatal(err)
	}

	next := [][]byte{append(slices.Clone(waits), "# two\n"...), append(slices.Clone(waits), "# three\n"...)}
	stop, looked := make(chan struct{}), make(chan int)
	go func() {
		times := 0
		defer func() { looked <- times }()
		for ; ; times++ {
			select {
			case <-stop:
				return
			default:
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Errorf("there is no program: %v", err)
				return
			}
			if size := info.Size(); size != int64(len(waits)) && size != int64(len(next[0])) && size != int64(len(next[1])) {
				t.Errorf("the program is %d bytes", size)
				return
			}
		}
	}()
	for i := range 40 {
		if err := data.PutProgram(next[i%2], path, 0o755, nil); err != nil {
			t.Error(err)
			break
		}
	}
	close(stop)
	if times := <-looked; times < 40 {
		t.Errorf("it looked only %d times", times)
	}

	files := filesIn(t, dir)
	if want := map[bool]int{true: 2, false: 1}[runtime.GOOS == "windows"]; len(files) != want {
		t.Errorf("while the first one runs: %q, want %d", files, want)
	}
	_ = in.Close()
	_ = running.Wait()
	machine.Until(func() bool { // Windows keeps the file of a program a moment past its end
		data.ClearReplaced(path)
		return len(filesIn(t, dir)) == 1
	})
	if files := filesIn(t, dir); len(files) != 1 {
		t.Errorf("after it: %q", files)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(next[1]) {
		t.Errorf("the last one is not in place: %v", err)
	}
}

// replaces has a copy of this test program replace the program it names, again and again.
const replaces = "QBS_TEST_REPLACES"

func init() {
	path := os.Getenv(replaces)
	if path == "" {
		return
	}
	program, err := os.ReadFile(path)
	for err == nil {
		if err = data.PutProgram(program, path, 0o755, nil); err == nil {
			_, err = os.Stdout.WriteString("replaced\n")
		}
	}
	os.Stderr.WriteString(err.Error())
	os.Exit(1)
}

func TestAnUpdateThatIsEndedAtAnyMomentLeavesAWholeProgram(t *testing.T) {
	path := filepath.Join(t.TempDir(), machine.Exe("qbs"))
	program := bytes.Repeat([]byte("whole"), 100_000)
	if err := os.WriteFile(path, program, 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for moment := range 40 {
		var said bytes.Buffer
		update := exec.Command(self)
		update.Env, update.Stderr = append(os.Environ(), replaces+"="+path), &said
		out, err := update.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := update.Start(); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(out, make([]byte, len("replaced\n"))); err != nil {
			t.Fatalf("it replaced nothing: %v %s", err, &said)
		}
		time.Sleep(time.Duration(moment) * 250 * time.Microsecond)
		_ = update.Process.Kill()
		_ = update.Wait()
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, program) {
			t.Fatalf("ended at moment %d, it leaves %d bytes, %v", moment, len(got), err)
		}
	}
}

// Windows refuses to open or to start what it takes for a virus, with an error of its own, or
// takes the file away. It may do so once the new program is in its place.
func TestAProgramThatIsTakenForAVirusLeavesTheEarlierOne(t *testing.T) {
	const virus = syscall.Errno(225) // ERROR_VIRUS_INFECTED, which no other system has
	for name, c := range map[string]struct {
		check func(file string, inPlace bool) error
		taken bool
	}{
		"while it is tried": {func(file string, _ bool) error {
			return fmt.Errorf("start %s: %w", file, &fs.PathError{Op: "fork/exec", Path: file, Err: virus})
		}, true},
		"in its place": {func(file string, inPlace bool) error {
			if inPlace {
				return &fs.PathError{Op: "fork/exec", Path: file, Err: virus}
			}
			return nil
		}, true},
		"gone from its place": {func(file string, inPlace bool) error {
			if !inPlace {
				return nil
			}
			if err := os.Remove(file); err != nil {
				t.Error(err)
			}
			_, err := os.Stat(file)
			return err
		}, runtime.GOOS == "windows"},
		"it only does not start there": {func(_ string, inPlace bool) error {
			if inPlace {
				return errors.New("it ends at once")
			}
			return nil
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "qbs.exe")
			if err := os.WriteFile(path, []byte("earlier"), 0o755); err != nil {
				t.Fatal(err)
			}
			err := data.PutProgram([]byte("later"), path, 0o755, func(file string) error { return c.check(file, file == path) })
			if got, _ := os.ReadFile(path); err == nil || string(got) != "earlier" || len(filesIn(t, dir)) != 1 {
				t.Errorf("%v, leaving %q in %q", err, got, filesIn(t, dir))
			}
			if taken := err != nil && strings.Contains(err.Error(), "for a virus"); taken != c.taken {
				t.Errorf("it says %v", err)
			}
		})
	}
}

func TestAProgramThatIsRefusedLeavesTheEarlierOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "qbs.exe")
	if err := os.WriteFile(path, []byte("earlier"), 0o755); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("refused")
	err := data.PutProgram([]byte("later"), path, 0o755, func(file string) error {
		if got, err := os.ReadFile(file); err != nil || string(got) != "later" || filepath.Ext(file) != ".exe" {
			t.Errorf("%s holds %q, %v", file, got, err)
		}
		return refused
	})
	if got, _ := os.ReadFile(path); err != refused || string(got) != "earlier" || len(filesIn(t, dir)) != 1 {
		t.Errorf("%v, leaving %q in %q", err, got, filesIn(t, dir))
	}
}

// Windows keeps the file of a program that runs, so there is one to put back after an update.
func TestPutBackTakesTheLastOneWhereNoneIsLeft(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "qbs.exe")
	for age, name := range []string{"qbs-7.new.exe", "qbs.exe", "qbs-9.old", "qbs-1.old", "qbs-window-3.old"} {
		file, at := filepath.Join(dir, name), time.Now().Add(-time.Duration(age)*time.Hour)
		if err := errors.Join(os.WriteFile(file, []byte(name), 0o755), os.Chtimes(file, at, at)); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(back bool, want string) {
		t.Helper()
		if got := data.PutBack(path); got != back {
			t.Errorf("PutBack = %v, want %v", got, back)
		}
		if got, _ := os.ReadFile(path); string(got) != want {
			t.Errorf("%q is there, want %q", got, want)
		}
	}
	holds(false, "qbs.exe")
	for _, want := range []string{"qbs-9.old", "qbs-1.old", ""} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		holds(want != "", want)
	}
}

func TestClearReplacedDeletesOnlyWhatAnUpdateLeft(t *testing.T) {
	dir := t.TempDir()
	keeps := []string{"qbs-12.new.exe", "qbs-2.0.old", "qbs-backup.old", "qbs-window-3.old", "qbs.exe", "qbs.old"}
	for _, name := range append([]string{"qbs-1.old", "qbs-7.new.exe", "qbs-8.new"}, keeps...) {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		if name == "qbs-12.new.exe" {
			continue // another qbs is putting it there now
		}
		hourAgo := time.Now().Add(-time.Hour)
		if err := os.Chtimes(path, hourAgo, hourAgo); err != nil {
			t.Fatal(err)
		}
	}
	data.ClearReplaced(filepath.Join(dir, "qbs.exe"))
	if files := filesIn(t, dir); !slices.Equal(files, keeps) {
		t.Errorf("it left %q, want %q", files, keeps)
	}
}

// While qbs writes a program it may start others, such as Git for its page. One that is only
// half started has every file of qbs open, and Linux starts no program that is open for writing.
func TestAProgramStartsAtOnceWhileOthersAreStarted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows starts a program without handing it the open files")
	}
	stop := make(chan struct{})
	var others sync.WaitGroup
	for range 8 {
		others.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					_ = exec.Command("true").Run()
				}
			}
		})
	}
	path := filepath.Join(t.TempDir(), "qbs")
	for i := range 50 {
		err := data.PutProgram([]byte("#!/bin/sh\necho qbs 1.2.3\n"), path, 0o755, func(file string) error {
			_, err := data.VersionOf(file)
			return err
		})
		if err != nil {
			t.Errorf("program %d: %v", i, err)
			break
		}
	}
	close(stop)
	others.Wait()
}
