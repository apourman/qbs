package domain_test

import (
	"strings"
	"testing"
	"time"

	overview "github.com/apourman/qbs/qbs/overview/domain"
)

func TestTicketLetsInOnlyWhereAndWhileItShould(t *testing.T) {
	key, now := overview.Key("a key"), time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	ticket := key.Ticket("4318", now)
	until, ok := key.Admits(ticket, "4318", now.Add(time.Minute))
	if !ok || !until.After(now.Add(time.Minute)) {
		t.Errorf("a fresh ticket: %v %v", until, ok)
	}
	if key.Ticket("4318", now) == ticket {
		t.Error("two tickets are the same, so using one would use up both")
	}
	expires, rest, _ := strings.Cut(ticket, ".")
	for name, c := range map[string]struct {
		key    overview.Key
		ticket string
		port   string
		at     time.Time
	}{
		"too late":        {key, ticket, "4318", now.Add(time.Hour)},
		"another port":    {key, ticket, "4319", now},
		"another key":     {overview.Key("other"), ticket, "4318", now},
		"made to last":    {key, "9" + expires + "." + rest, "4318", now},
		"nothing":         {key, "", "4318", now},
		"half":            {key, expires + ".", "4318", now},
		"the pass itself": {key, key.Pass("4318"), "4318", now},
	} {
		if _, ok := c.key.Admits(c.ticket, c.port, c.at); ok {
			t.Errorf("%s: let in", name)
		}
	}
}

func TestKeyKeepsItsUsesApart(t *testing.T) {
	key := overview.Key("a key")
	said := map[string]string{"pass": key.Pass("4318"), "files of a": key.Files("a"), "files of b": key.Files("b"), "ask": key.Asks("GET /x", "4318", "1"), "answer": key.Answers("GET /x", "4318", "1"), "other question": key.Asks("GET /y", "4318", "1"), "another port": key.Asks("GET /x", "4319", "1"), "pass there": key.Pass("4319")}
	seen := map[string]string{}
	for use, value := range said {
		if other := seen[value]; other != "" || strings.Contains(value, "a key") {
			t.Errorf("%s is the same as %s, or gives the key away: %s", use, other, value)
		}
		seen[value] = use
	}
	if !overview.Same(key.Pass("4318"), key.Pass("4318")) || overview.Same(key.Pass("4318"), "") || overview.Same("", "") {
		t.Error("Same is wrong")
	}
}
