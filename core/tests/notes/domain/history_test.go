package domain_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
)

func TestOnlySmallFilesAreKeptOnceTheVersionsTakeMuchRoom(t *testing.T) {
	const kb, mb = int64(1 << 10), int64(1 << 20)
	for _, c := range []struct {
		size  int64
		text  bool
		used  int64
		keeps bool
	}{
		{4 * mb, true, 0, true}, {4*mb + 1, true, 0, false},
		{mb, false, 0, true}, {mb + 1, false, 0, false},
		{4 * mb, true, 512*mb - 1, true}, {4 * mb, true, 512 * mb, false},
		{100 * kb, true, 900 * mb, true}, {100 * kb, false, 900 * mb, true}, {100*kb + 1, true, 512 * mb, false},
	} {
		if got := notes.Keeps(c.size, c.text, c.used); got != c.keeps {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
