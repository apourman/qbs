package data_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apourman/qbs/core/shared/data"
)

// Temporary, for Backlog 309.

// load keeps the processors and the disk busy, as the tests of other packages do.
func load(t *testing.T) (end func()) {
	dir := t.TempDir()
	var stop atomic.Bool
	var busy sync.WaitGroup
	for n := range 4 {
		busy.Go(func() {
			for x := 1; !stop.Load(); x = x*31 + 7 {
			}
		})
		busy.Go(func() {
			whole := make([]byte, 8<<20)
			for !stop.Load() {
				at := filepath.Join(dir, fmt.Sprint(n))
				file, err := os.Create(at)
				if err != nil {
					continue
				}
				_, _ = file.Write(whole)
				_ = file.Sync()
				file.Close()
				_ = os.Remove(at)
			}
		})
	}
	return func() { stop.Store(true); busy.Wait() }
}

func posixly(from, to string) error {
	root, err := os.OpenRoot(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Rename(filepath.Base(from), filepath.Base(to))
}

func TestProbeUnderLoad(t *testing.T) {
	raw := func(names int, rename func(from, to string) error) func(program []byte, path string) error {
		rounds := 0
		return func(program []byte, path string) error {
			rounds++
			file, old := filepath.Join(filepath.Dir(path), fmt.Sprintf("qbs-%d.new.exe", rounds)), filepath.Join(filepath.Dir(path), fmt.Sprintf("qbs-%d.old", rounds))
			if err := os.WriteFile(file, program, 0o755); err != nil {
				return err
			}
			if names == 2 {
				if err := os.Link(path, old); err != nil {
					return err
				}
				defer os.Remove(old)
			}
			var err error
			for range 200 {
				if err = rename(file, path); err == nil {
					return nil
				}
				time.Sleep(time.Millisecond)
			}
			return err
		}
	}
	ways := []struct {
		name string
		put  func(program []byte, path string) error
	}{
		{"PutProgram", func(program []byte, path string) error { return data.PutProgram(program, path, 0o755, nil) }},
	}
	if os.Getenv("QBS_RAW") != "" {
		ways = append(ways[:0:0], []struct {
			name string
			put  func(program []byte, path string) error
		}{
			{"MoveFileEx, 1 name", raw(1, os.Rename)}, {"MoveFileEx, 2 names", raw(2, os.Rename)},
			{"POSIX, 1 name", raw(1, posixly)}, {"POSIX, 2 names", raw(2, posixly)},
		}...)
	}
	for _, way := range ways {
		for _, size := range []int{5, 8 << 20} {
			for _, looks := range []string{"stat", "open"} {
				t.Run(fmt.Sprintf("%s, %d bytes, %s", way.name, size, looks), func(t *testing.T) {
					defer load(t)()
					path := filepath.Join(t.TempDir(), "qbs.exe")
					program := make([]byte, size)
					if err := os.WriteFile(path, program, 0o755); err != nil {
						t.Fatal(err)
					}
					var stop atomic.Bool
					var looked, none, gaps, longest atomic.Int64
					var watchers sync.WaitGroup
					for range 2 {
						watchers.Go(func() {
							var since time.Time
							for !stop.Load() {
								var err error
								if looks == "stat" {
									_, err = os.Stat(path)
								} else {
									var file *os.File
									if file, err = os.Open(path); err == nil {
										file.Close()
									}
								}
								looked.Add(1)
								if errors.Is(err, fs.ErrNotExist) {
									none.Add(1)
									if since.IsZero() {
										since = time.Now()
										gaps.Add(1)
									}
									longest.Store(max(longest.Load(), int64(time.Since(since))))
								} else {
									since = time.Time{}
								}
							}
						})
					}
					rounds, failed := 0, 0
					for until := time.Now().Add(25 * time.Second); time.Now().Before(until); rounds++ {
						if err := way.put(program, path); err != nil {
							failed++
						}
					}
					stop.Store(true)
					watchers.Wait()
					t.Logf("RESULT %s, %d bytes, %s: replaced %d times, %d failed; looked %d times, none %d times in %d gaps, the longest %v", way.name, size, looks, rounds, failed, looked.Load(), none.Load(), gaps.Load(), time.Duration(longest.Load()))
				})
			}
		}
	}
}
