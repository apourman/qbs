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
)

// Temporary, for Backlog 309.
func TestProbeOneStep(t *testing.T) {
	posix := func(from, to string) error {
		root, err := os.OpenRoot(filepath.Dir(to))
		if err != nil {
			return err
		}
		defer root.Close()
		return root.Rename(filepath.Base(from), filepath.Base(to))
	}
	for _, way := range []string{"MoveFileEx", "POSIX"} {
		for _, names := range []int{1, 2} {
			for _, looks := range []string{"stat", "open"} {
				t.Run(fmt.Sprintf("%s, %d names, %s", way, names, looks), func(t *testing.T) {
					dir := t.TempDir()
					path := filepath.Join(dir, "qbs.exe")
					if err := os.WriteFile(path, []byte("one"), 0o755); err != nil {
						t.Fatal(err)
					}
					var stop atomic.Bool
					var looked, none atomic.Int64
					var first atomic.Pointer[error]
					var watchers sync.WaitGroup
					for range 3 {
						watchers.Go(func() {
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
									first.CompareAndSwap(nil, &err)
								}
							}
						})
					}
					rounds, denied, refused := 0, 0, 0
					for until := time.Now().Add(15 * time.Second); time.Now().Before(until); rounds++ {
						file, old := filepath.Join(dir, fmt.Sprintf("qbs-%d.new.exe", rounds)), filepath.Join(dir, fmt.Sprintf("qbs-%d.old", rounds))
						if err := os.WriteFile(file, []byte("two"), 0o755); err != nil {
							t.Fatal(err)
						}
						if names == 2 {
							if err := os.Link(path, old); err != nil {
								refused++
							}
						}
						rename := os.Rename
						if way == "POSIX" {
							rename = posix
						}
						for try := 0; try < 1000; try++ {
							if rename(file, path) == nil {
								break
							}
							denied++
						}
						if names == 2 {
							_ = os.Remove(old)
						}
					}
					stop.Store(true)
					watchers.Wait()
					said := ""
					if err := first.Load(); err != nil {
						said = (*err).Error()
					}
					t.Logf("%d rounds, %d renames denied, %d links refused; looked %d times, found none %d times %s", rounds, denied, refused, looked.Load(), none.Load(), said)
				})
			}
		}
	}
}
