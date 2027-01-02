package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/apourman/qbs/core/forgejo/domain"
)

func TestPasswordRefusal(t *testing.T) {
	for password, ok := range map[string]bool{
		"":                       false,
		"seven77":                false,
		"eight888":               true,
		"ünïcödé!":               true,
		"with a space":           true,
		"two\nlines":             false,
		strings.Repeat("x", 201): false,
	} {
		if refusal := domain.PasswordRefusal(password); (refusal == "") != ok {
			t.Errorf("%q: %q", password, refusal)
		}
	}
}

func TestUpdateDue(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	failed := func(version string, ago time.Duration) *domain.Held {
		return &domain.Held{Version: version, Since: now.Add(-ago)}
	}
	for name, c := range map[string]struct {
		version, newest string
		held            *domain.Held
		due             bool
	}{
		"a newer one":                     {"15.0.9", "15.0.15", nil, true},
		"the same":                        {"15.0.15", "15.0.15", nil, false},
		"what a newer qbs has updated":    {"16.0.1", "15.0.15", nil, false},
		"one that failed an hour ago":     {"15.0.9", "15.0.15", failed("15.0.15", time.Hour), false},
		"one that failed yesterday":       {"15.0.9", "15.0.15", failed("15.0.15", 24*time.Hour), true},
		"one after another that failed":   {"15.0.9", "15.0.16", failed("15.0.15", time.Hour), true},
		"something that names no version": {"", "15.0.15", nil, false},
	} {
		if due := domain.UpdateDue(c.version, c.newest, c.held, now); due != c.due {
			t.Errorf("%s: %v", name, due)
		}
	}
}
