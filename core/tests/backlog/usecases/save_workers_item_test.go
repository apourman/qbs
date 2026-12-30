package usecases_test

import (
	"strings"
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	"github.com/apourman/qbs/core/backlog/usecases"
)

func TestAWorkerSavesWhatIsItsOwnAndNoStatus(t *testing.T) {
	// with is the item as it is, with fields changed.
	with := func(fields ...string) backlog.Item {
		item := backlog.Item{"id": "001-a", "title": "A", "status": "doing", "kind": "bug", "body": "Seen.", "version": "v1"}
		for i := 0; i < len(fields); i += 2 {
			item[fields[i]] = fields[i+1]
		}
		return item
	}
	for name, c := range map[string]struct {
		item   backlog.Item
		theirs bool
		want   backlog.Refusal
	}{
		"its own text":                        {with("body", "New.", "kind", "", "area", "cranes"), true, ""},
		"its own, without a status":           {with("status", ""), true, ""},
		"its own as done":                     {with("status", "done"), true, backlog.StatusNotTheirs},
		"its own as open":                     {with("status", "open"), true, backlog.StatusNotTheirs},
		"done, in a field like status":        {backlog.Item{"id": "001-a", "title": "A", "status ": "done", "version": "v1"}, true, backlog.StatusNotTheirs},
		"done, inside another field":          {with("x\nstatus", "done"), true, backlog.BadField},
		"its own, with a second status field": {with("status ", "done"), true, backlog.BadField},
		"a stale copy":                        {with("version", "v0"), true, backlog.Stale},
		"no version":                          {with("version", ""), true, backlog.Stale},
		"no title":                            {with("title", " "), true, backlog.NoTitle},
		"one that is not there":               {with("id", "009-z"), false, backlog.Unknown},
		"more at the end of another":          {with("body", "Seen.\n\nMore."), false, ""},
		"another text for another":            {with("body", "More."), false, backlog.ItemNotTheirs},
		"another field for another":           {with("kind", "idea"), false, backlog.ItemNotTheirs},
		"a new field for another":             {with("tags", "x"), false, backlog.ItemNotTheirs},
		"a new one":                           {backlog.Item{"title": "B"}, false, ""},
		"a new one that is done":              {backlog.Item{"title": "B", "status": "done"}, false, backlog.StatusNotTheirs},
		"a new one, done in a field like it":  {backlog.Item{"title": "B", "status ": "done"}, false, backlog.StatusNotTheirs},
		"a new one, done in another field":    {backlog.Item{"title": "B", "x\nstatus": "done"}, false, backlog.BadField},
	} {
		s := two()
		s.items["001-a"] = with()
		worker := backlog.NewWorker(map[bool]string{true: "001-a", false: "002-b"}[c.theirs])
		saved, err := usecases.NewSaveWorkersItemUseCase(s).Execute(usecases.SaveWorkersItemInput{Worker: worker, Item: c.item})
		if err != nil || saved.Refusal != c.want {
			t.Errorf("%s: %q, %v", name, saved.Refusal, err)
		}
		status := strings.TrimSpace(s.items["001-a"]["status"])
		if c.want != "" && s.saved != 0 || status != "doing" {
			t.Errorf("%s: it was saved %d times and is %s", name, s.saved, status)
		}
		if c.want == "" && c.item["id"] == "" && saved.Item["status"] != "open" {
			t.Errorf("%s: it is %+v", name, saved.Item)
		}
	}
}

func TestAWorkerLogsSoMuch(t *testing.T) {
	s, worker := two(), backlog.NewWorker("")
	log := usecases.NewSaveWorkersItemUseCase(s)
	for i := range 51 {
		saved, err := log.Execute(usecases.SaveWorkersItemInput{Worker: worker, Item: backlog.Item{"title": "B"}})
		if want := map[bool]backlog.Refusal{true: backlog.EnoughLogged}[i == 50]; err != nil || saved.Refusal != want {
			t.Fatalf("item %d: %q, %v", i+1, saved.Refusal, err)
		}
	}
	// What it logged is its own.
	saved, err := log.Execute(usecases.SaveWorkersItemInput{Worker: worker, Item: backlog.Item{"id": "003-c", "title": "Better"}})
	if err != nil || saved.Refusal != "" || s.items["003-c"]["title"] != "Better" {
		t.Errorf("%q, %v, %v", saved.Refusal, err, s.items["003-c"])
	}
}
