package data_test

import (
	"sync"
	"testing"

	projectfiles "github.com/apourman/qbs/core/projects/data"
	projects "github.com/apourman/qbs/core/projects/domain"
)

func TestTryReadAndSaveAtOnce(t *testing.T) {
	store := projectfiles.Settings{Home: t.TempDir()}
	notes := t.TempDir()
	if err := store.Save(projects.Settings{Code: projects.OnlyHere, Notes: notes}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	said, reads, gone := map[string]int{}, 0, 0
	stop := make(chan struct{})
	for range 3 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				got, err := store.Settings()
				mu.Lock()
				reads++
				if err != nil {
					said["read: "+err.Error()[max(0, len(err.Error())-90):]]++
				} else if got.Notes != notes {
					gone++
				}
				mu.Unlock()
			}
		})
	}
	for range 2000 {
		if err := store.Save(projects.Settings{Code: projects.OnlyHere, Notes: notes}); err != nil {
			mu.Lock()
			said["save: "+err.Error()[max(0, len(err.Error())-60):]]++
			mu.Unlock()
		}
	}
	close(stop)
	wg.Wait()
	t.Logf("%d reads, %d found no file; %v", reads, gone, said)
}
