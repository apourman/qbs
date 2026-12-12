package backlogfiles

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/apourman/qbs/internal/domain/backlog"
)

func TestConcurrentAddsGetDistinctNumbers(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	const n = 20
	ids := make(chan string, n)
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			item, err := s.Add(backlog.Item{"title": "Same title"})
			ids <- item["id"]
			errs <- err
		}()
	}
	seen := map[string]bool{}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
		num, _, _ := strings.Cut(<-ids, "-")
		if seen[num] {
			t.Fatalf("number %s used twice", num)
		}
		seen[num] = true
	}
	if matches, _ := filepath.Glob(filepath.Join(s.Dir, ".*")); len(matches) != 0 {
		t.Errorf("claims left behind: %v", matches)
	}
}
