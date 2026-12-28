package usecases_test

import (
	"errors"
	"io/fs"
	"maps"
	"testing"
	"time"

	backlog "github.com/apourman/qbs/qbs/backlog/domain"
	"github.com/apourman/qbs/qbs/backlog/usecases"
)

// store holds items by id, and fails with err when it has one.
type store struct {
	items map[string]backlog.Item
	err   error
	saved int
}

func (s *store) List() ([]backlog.Item, error) {
	return []backlog.Item{s.items["001-a"], s.items["002-b"]}, s.err
}

func (s *store) Get(id string) (backlog.Item, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.items[id] == nil {
		return nil, fs.ErrNotExist
	}
	return maps.Clone(s.items[id]), nil
}

func (s *store) Put(item backlog.Item) (backlog.Item, error) {
	s.saved++
	s.items[item["id"]] = item
	return item, s.err
}

func (s *store) Add(item backlog.Item) (backlog.Item, error) {
	item["id"] = "003-c"
	return s.Put(item)
}

func two() *store {
	return &store{items: map[string]backlog.Item{
		"001-a": {"id": "001-a", "title": "A", "status": "open", "ticket": "#1", "version": "v1"},
		"002-b": {"id": "002-b", "title": "B", "status": "open", "blocked-by": "001", "version": "v1"},
	}}
}

func TestListItemsKeepsWhatCouldBeReadBesideTheProblem(t *testing.T) {
	s := two()
	s.err = errors.New("003-c.md is too large")
	items, err := usecases.NewListItemsUseCase(s).Execute()
	if err != s.err || len(items) != 2 || items[1]["waits-on"] != "001" {
		t.Errorf("Execute() = %v, %v, want both items, the second waiting, and the problem", items, err)
	}
}

func TestCreateItemFillsDefaultsAndNeedsATitle(t *testing.T) {
	s := two()
	createItem := usecases.NewCreateItemUseCase(s)
	made, err := createItem.Execute(backlog.Item{"title": "C"})
	if err != nil || made.Refusal != "" || made.Item["id"] != "003-c" || made.Item["status"] != "open" || made.Item["created"] != time.Now().Format("2006-01-02") {
		t.Errorf("Execute() = %+v, %v, want an open item created today", made, err)
	}
	made, err = createItem.Execute(backlog.Item{"title": " "})
	if err != nil || made.Refusal != backlog.NoTitle || s.saved != 1 {
		t.Errorf("without a title: %+v, %v, %d saved, want a refusal and nothing more saved", made, err, s.saved)
	}
}

func TestUpdateItemRefusesUnknownItemsAndStaleCopies(t *testing.T) {
	for name, c := range map[string]struct {
		id      string
		changes backlog.Item
		want    backlog.Refusal
	}{
		"current copy":   {"001-a", backlog.Item{"status": "done", "version": "v1"}, ""},
		"no version":     {"001-a", backlog.Item{"status": "done"}, ""},
		"another's id":   {"001-a", backlog.Item{"status": "done", "id": "002-b"}, ""},
		"stale copy":     {"001-a", backlog.Item{"status": "done", "version": "v0"}, backlog.Stale},
		"unknown item":   {"009-z", backlog.Item{"status": "done"}, backlog.Unknown},
		"unknown, stale": {"009-z", backlog.Item{"version": "v0"}, backlog.Unknown},
	} {
		s := two()
		updated, err := usecases.NewUpdateItemUseCase(s).Execute(usecases.UpdateItemInput{ID: c.id, Changes: c.changes})
		if err != nil || updated.Refusal != c.want {
			t.Errorf("%s: refusal %q, %v, want %q", name, updated.Refusal, err, c.want)
		}
		if c.want != "" {
			if s.saved != 0 {
				t.Errorf("%s: saved all the same", name)
			}
			continue
		}
		if got := s.items["001-a"]; got["status"] != "done" || got["ticket"] != "#1" || got["id"] != "001-a" || s.items["002-b"]["status"] != "open" {
			t.Errorf("%s: saved %v", name, s.items)
		}
	}
}

func TestUpdateItemReportsAnItemItCannotRead(t *testing.T) {
	s := two()
	s.err = errors.New("too large")
	updated, err := usecases.NewUpdateItemUseCase(s).Execute(usecases.UpdateItemInput{ID: "001-a"})
	if err != s.err || updated.Refusal != "" || s.saved != 0 {
		t.Errorf("Execute() = %+v, %v, want the failure and nothing saved", updated, err)
	}
}
