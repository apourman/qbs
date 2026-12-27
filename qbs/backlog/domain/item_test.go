package domain

import (
	"strings"
	"testing"
)

func TestMarkWaitingNamesOnlyUnfinishedBlockers(t *testing.T) {
	items := []Item{
		{"id": "001-a", "status": "done"},
		{"id": "002-b", "status": "open"},
		{"id": "003-c", "status": "open", "blocked-by": "001, 002"},
		{"id": "004-d", "status": "open", "blocked-by": "1"},
		{"id": "005-e", "status": "done", "blocked-by": "002"},
		{"id": "006-f", "status": "open", "blocked-by": "009"},
	}
	MarkWaiting(items)
	for i, want := range []string{"", "", "002", "", "", "009"} {
		if got := items[i]["waits-on"]; got != want {
			t.Errorf("%s waits on %q, want %q", items[i]["id"], got, want)
		}
	}
	if text := string(Serialize(items[2])); strings.Contains(text, "waits-on") {
		t.Errorf("waits-on was saved:\n%s", text)
	}
}
