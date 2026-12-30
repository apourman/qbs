package usecases_test

import (
	"io/fs"
	"maps"

	"github.com/apourman/qbs/core/backlog/data"
	backlog "github.com/apourman/qbs/core/backlog/domain"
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

func (*store) Read(text string) backlog.Item { return data.Store{}.Read(text) }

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
