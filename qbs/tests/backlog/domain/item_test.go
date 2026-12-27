package domain_test

import (
	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	"strings"
	"testing"
)

func TestMarkWaitingNamesOnlyUnfinishedBlockers(t *testing.T) {
	items := []backlog.Item{
		{"id": "001-a", "status": "done"},
		{"id": "002-b", "status": "open"},
		{"id": "003-c", "status": "open", "blocked-by": "001, 002"},
		{"id": "004-d", "status": "open", "blocked-by": "1"},
		{"id": "005-e", "status": "done", "blocked-by": "002"},
		{"id": "006-f", "status": "open", "blocked-by": "009"},
	}
	backlog.MarkWaiting(items)
	for i, want := range []string{"", "", "002", "", "", "009"} {
		if got := items[i]["waits-on"]; got != want {
			t.Errorf("%s waits on %q, want %q", items[i]["id"], got, want)
		}
	}
	if text := string(backlog.Serialize(items[2])); strings.Contains(text, "waits-on") {
		t.Errorf("waits-on was saved:\n%s", text)
	}
}
