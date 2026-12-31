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
func TestProbePutProgram(t *testing.T) {
	for _, size := range []int{5, 8 << 20} {
		for _, others := range []int{1, 3} {
			for _, looks := range []string{"stat", "open"} {
				t.Run(fmt.Sprintf("%d bytes, %d others, %s", size, others, looks), func(t *testing.T) {
					path := filepath.Join(t.TempDir(), "qbs.exe")
					program := make([]byte, size)
					if err := os.WriteFile(path, program, 0o755); err != nil {
						t.Fatal(err)
					}
					var stop atomic.Bool
					var looked, none, gaps, longest atomic.Int64
					var watchers sync.WaitGroup
					for range others {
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
					for until := time.Now().Add(20 * time.Second); time.Now().Before(until); rounds++ {
						if err := data.PutProgram(program, path, 0o755, nil); err != nil {
							failed++
						}
					}
					stop.Store(true)
					watchers.Wait()
					t.Logf("replaced %d times, %d failed; looked %d times, found none %d times in %d gaps, the longest %v", rounds, failed, looked.Load(), none.Load(), gaps.Load(), time.Duration(longest.Load()))
				})
			}
		}
	}
}
