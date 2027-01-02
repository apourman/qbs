package domain_test

import (
	"testing"

	shared "github.com/apourman/qbs/core/shared/domain"
)

func TestReleasesCompareByNumber(t *testing.T) {
	for _, c := range []struct {
		version, than string
		older         bool
	}{
		{"1.9.0", "1.10.0", true},
		{"1.10.0", "1.9.0", false},
		{"1.9.9", "2.0.0", true},
		{"1.9.0", "1.9.0", false},
		{"1.9.0", "1.10.0-beta.1", true},
		{"1.10.0-beta.1", "1.9.0", false},
		{"1.10.0-beta.1", "1.10.0", true},
		{"1.10.0", "1.10.0-beta.1", false},
		{"1.10.0-beta.9", "1.10.0-beta.10", true},
		{"1.10.0-beta.10", "1.10.0-beta.9", false},
		{"1.10.0-beta.1", "1.10.0-beta.1", false},
		{"1.10.0-beta.2", "1.10.1-beta.1", true},
	} {
		if got := shared.Older(c.version, c.than); got != c.older {
			t.Errorf("%s older than %s: %v", c.version, c.than, got)
		}
	}
	for version, want := range map[string]bool{"0.76.0": true, "0.77.0-beta.1": true, "0.77.0-beta": false, "0.77.0-beta.1\n": false, "0.77.0-rc.1": false, "dev": false, "": false, "v0.76.0": false, "0.76.0+dirty": false, "0.76.0\n": false, `0.76.0"><b>`: false} {
		if got := shared.Released(version); got != want {
			t.Errorf("%q is that of a release: %v", version, got)
		}
	}
}
