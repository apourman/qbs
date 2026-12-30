package data_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/apourman/qbs/core/shared/data"
)

func TestFilesTooLargeCountTowardsWhatAProjectMayUse(t *testing.T) {
	large := bytes.Repeat([]byte("x"), 5<<20)
	var allowance data.Allowance
	// 64 MB takes fifteen files read up to 4 MB each; the sixteenth goes past it.
	for i := 1; i <= 15; i++ {
		_, err := allowance.Read("large.md", bytes.NewReader(large))
		if err == nil || errors.Is(err, data.ErrFull) || !strings.Contains(err.Error(), "large.md is larger than 4 MB") {
			t.Fatalf("file %d: %v", i, err)
		}
	}
	for _, file := range [][]byte{large, []byte("small")} {
		_, err := allowance.Read("next.md", bytes.NewReader(file))
		if !errors.Is(err, data.ErrFull) || !strings.Contains(err.Error(), "next.md and those after it") {
			t.Fatalf("after 64 MB: %v", err)
		}
	}
}
