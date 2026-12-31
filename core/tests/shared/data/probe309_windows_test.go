package data_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/apourman/qbs/tools/testkit/machine"
)

// Temporary, for Backlog 309.

func posixly(from, to string) error {
	root, err := os.OpenRoot(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Rename(filepath.Base(from), filepath.Base(to))
}

func number(err error) string {
	var no syscall.Errno
	if errors.As(err, &no) {
		return fmt.Sprintf("%d", uintptr(no))
	}
	return fmt.Sprint(err)
}

// The earlier swap with a running program at path, step by step.
func TestProbeOldSwapSteps(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	for _, way := range []string{"MoveFileEx", "POSIX"} {
		for _, running := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, running %v", way, running), func(t *testing.T) {
				rename := os.Rename
				if way == "POSIX" {
					rename = posixly
				}
				said := map[string]int{}
				rounds, last, slowest := 0, 0, time.Duration(0)
				none := 0
				for until := time.Now().Add(60 * time.Second); time.Now().Before(until); rounds++ {
					dir := t.TempDir()
					path, file, old := filepath.Join(dir, "qbs.exe"), filepath.Join(dir, "qbs-1.new.exe"), filepath.Join(dir, "qbs-1.old")
					if err := os.WriteFile(path, program, 0o755); err != nil {
						t.Fatal(err)
					}
					end := func() {}
					if running {
						end = machine.Wait(t, path, "")
					}
					var stop atomic.Bool
					var gone atomic.Int64
					var watcher sync.WaitGroup
					watcher.Go(func() {
						for !stop.Load() {
							if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
								gone.Add(1)
							}
						}
					})
					new, _ := os.Create(file)
					_, _ = new.Write(program)
					_ = new.Sync()
					new.Close()
					began, steps := time.Now(), ""
					for {
						if err := rename(file, path); err == nil {
							steps += " R"
							break
						} else {
							steps += " r" + number(err)
						}
						single := os.Link(path, old)
						if single != nil {
							steps += " l" + number(single)
							said["link "+number(single)]++
						} else {
							if err := rename(file, path); err == nil {
								steps += " LR"
								break
							} else {
								steps += " Lr" + number(err)
							}
							if err := os.Remove(old); err != nil {
								steps += " d" + number(err)
								said["remove "+number(err)]++
							}
						}
						if time.Since(began) > 2*time.Second {
							if single != nil {
								last++
							}
							steps += " END"
							break
						}
						time.Sleep(20 * time.Millisecond)
					}
					took := time.Since(began)
					stop.Store(true)
					watcher.Wait()
					end()
					if slowest < took {
						slowest = took
					}
					if gone.Load() > 0 {
						none++
					}
					if took > 500*time.Millisecond || gone.Load() > 0 {
						if len(steps) > 300 {
							steps = steps[:200] + " … " + steps[len(steps)-90:]
						}
						t.Logf("round %d took %v, %d looks found none:%s", rounds, took, gone.Load(), steps)
					}
				}
				t.Logf("RESULT %s, running %v: %d rounds, %d came to the last way, %d with a moment without one, slowest %v; %v", way, running, rounds, last, none, slowest, said)
			})
		}
	}
}
