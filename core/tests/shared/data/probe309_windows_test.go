package data_test

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// Temporary, for Backlog 309.

var replaceFile = syscall.NewLazyDLL("kernel32.dll").NewProc("ReplaceFileW")

func w(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }

func posix(from, to string) error {
	root, err := os.OpenRoot(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Rename(filepath.Base(from), filepath.Base(to))
}

func why(err error) string {
	var no syscall.Errno
	if errors.As(err, &no) {
		return fmt.Sprintf("%d %v", uintptr(no), no)
	}
	return fmt.Sprint(err)
}

func TestProbeWaysToReplace(t *testing.T) {
	waits := machine.Carrying(t, "#!/bin/sh\necho runs\nread nothing\n")
	t.Logf("%d bytes", len(waits))
	for name, way := range map[string]func(said map[string]int, file, path, old string) error{
		"MoveFileEx alone": func(said map[string]int, file, path, old string) error { return os.Rename(file, path) },
		"POSIX alone":      func(said map[string]int, file, path, old string) error { return posix(file, path) },
		"link, MoveFileEx": func(said map[string]int, file, path, old string) error {
			if err := os.Link(path, old); err != nil {
				said["link: "+why(err)]++
				return err
			}
			err := os.Rename(file, path)
			if err != nil {
				if err := os.Remove(old); err != nil {
					said["remove: "+why(err)]++
				}
			}
			return err
		},
		"link, POSIX": func(said map[string]int, file, path, old string) error {
			if err := os.Link(path, old); err != nil {
				said["link: "+why(err)]++
				return err
			}
			err := posix(file, path)
			if err != nil {
				if err := os.Remove(old); err != nil {
					said["remove: "+why(err)]++
				}
			}
			return err
		},
		"ReplaceFile": func(said map[string]int, file, path, old string) error {
			if ok, _, err := replaceFile.Call(w(path), w(file), w(old), 0, 0, 0); ok == 0 {
				return err
			}
			return nil
		},
	} {
		for _, looks := range []string{"stat", "open", "start"} {
			t.Run(name+" beside "+looks, func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "qbs.exe")
				if err := os.WriteFile(path, waits, 0o755); err != nil {
					t.Fatal(err)
				}
				running := exec.Command(path)
				in, _ := running.StdinPipe()
				out, _ := running.StdoutPipe()
				if err := running.Start(); err != nil {
					t.Fatal(err)
				}
				defer func() { in.Close(); _ = running.Wait() }()
				if _, err := io.ReadAtLeast(out, make([]byte, 16), 4); err != nil {
					t.Fatal(err)
				}
				var stop atomic.Bool
				var looked, gone atomic.Int64
				var mu sync.Mutex
				others := map[string]int{}
				var watchers sync.WaitGroup
				for range 3 {
					watchers.Go(func() {
						for !stop.Load() {
							var err error
							switch looks {
							case "stat":
								_, err = os.Stat(path)
							case "open":
								var file *os.File
								if file, err = os.Open(path); err == nil {
									file.Close()
								}
							case "start":
								cmd := exec.Command(path)
								_, err = cmd.Output()
							}
							looked.Add(1)
							if errors.Is(err, fs.ErrNotExist) {
								gone.Add(1)
							} else if err != nil {
								mu.Lock()
								others[why(err)]++
								mu.Unlock()
							}
						}
					})
				}
				said, slowest := map[string]int{}, time.Duration(0)
				rounds, failed := 0, 0
				for until := time.Now().Add(8 * time.Second); time.Now().Before(until); rounds++ {
					file, old := filepath.Join(dir, fmt.Sprintf("qbs-%d.new.exe", rounds)), filepath.Join(dir, fmt.Sprintf("qbs-%d.old", rounds))
					if err := os.WriteFile(file, append(slices.Clone(waits), "# next\n"...), 0o755); err != nil {
						t.Fatal(err)
					}
					began := time.Now()
					for {
						err := way(said, file, path, old)
						if err == nil {
							break
						}
						said["way: "+why(err)]++
						if time.Since(began) > time.Second {
							failed++
							break
						}
						time.Sleep(10 * time.Millisecond)
					}
					slowest = max(slowest, time.Since(began))
				}
				stop.Store(true)
				watchers.Wait()
				t.Logf("%d rounds, %d failed, slowest %v; looked %d times, gone %d, else %v; said %v", rounds, failed, slowest, looked.Load(), gone.Load(), others, said)
			})
		}
	}
}

// What Windows says of the text that every scanner takes for a virus, which harms nothing.
func TestProbeWhatDefenderSays(t *testing.T) {
	text := strings.Join([]string{`X5O!P%@AP[4\PZX54(P^)7CC)7}$`, `EICAR-STANDARD-ANTIVIRUS`, `-TEST-FILE!$H+H*`}, "")
	for round := range 3 {
		dir := t.TempDir()
		path := filepath.Join(dir, "qbs-1.new.exe")
		began := time.Now()
		at := func(what string, err error) { t.Logf("%d %8v %s: %v", round, time.Since(began).Round(time.Millisecond), what, why(err)) }
		file, err := os.Create(path)
		at("create", err)
		_, err = file.WriteString(text)
		at("write", err)
		at("sync", file.Sync())
		at("close", file.Close())
		if round == 1 {
			at("start", exec.Command(path, "--version").Run())
		}
		if round == 2 {
			at("rename", os.Rename(path, filepath.Join(dir, "qbs.exe")))
			path = filepath.Join(dir, "qbs.exe")
			at("start", exec.Command(path, "--version").Run())
		}
		for range 8 {
			_, err := os.Stat(path)
			at("stat", err)
			_, err = os.ReadFile(path)
			at("read", err)
			if errors.Is(err, fs.ErrNotExist) {
				break
			}
			time.Sleep(700 * time.Millisecond)
		}
		at("rename", os.Rename(path, filepath.Join(dir, "after.exe")))
		at("start", exec.Command(path).Run())
	}
}
