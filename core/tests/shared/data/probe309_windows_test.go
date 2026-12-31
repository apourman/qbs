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

// load has the disk begin and end small files all the time, as the tests of other packages do.
func load(t *testing.T) (end func()) {
	dir := t.TempDir()
	var stop atomic.Bool
	var busy sync.WaitGroup
	for n := range 6 {
		busy.Go(func() {
			for i := 0; !stop.Load(); i++ {
				at := filepath.Join(dir, fmt.Sprintf("%d-%d", n, i%50))
				_ = os.WriteFile(at, []byte("small"), 0o644)
				_ = os.Rename(at, at+"-renamed")
				_ = os.Remove(at + "-renamed")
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
		for _, looks := range []string{"stat", "open"} {
			t.Run(way.name+", "+looks, func(t *testing.T) {
				defer load(t)()
				path := filepath.Join(t.TempDir(), "qbs.exe")
				if err := os.WriteFile(path, []byte("small"), 0o755); err != nil {
					t.Fatal(err)
				}
				var stop atomic.Bool
				var looked, none atomic.Int64
				var gaps []time.Duration
				var watchers sync.WaitGroup
				for n := range 2 {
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
								}
							} else if !since.IsZero() {
								if n == 0 {
									gaps = append(gaps, time.Since(since).Round(10*time.Microsecond))
								}
								since = time.Time{}
							}
						}
					})
				}
				rounds, failed := 0, 0
				for until := time.Now().Add(70 * time.Second); time.Now().Before(until); rounds++ {
					if err := way.put([]byte("small"), path); err != nil {
						failed++
					}
				}
				stop.Store(true)
				watchers.Wait()
				t.Logf("RESULT %s, %s: replaced %d times, %d failed; looked %d times, none %d times; %d gaps %v", way.name, looks, rounds, failed, looked.Load(), none.Load(), len(gaps), gaps)
			})
		}
	}
}
