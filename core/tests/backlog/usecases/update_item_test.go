package usecases_test

import (
	"errors"
	"io/fs"
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	"github.com/apourman/qbs/core/backlog/usecases"
)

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

// vanishing is a store whose item goes before it is saved.
type vanishing struct{ *store }

func (vanishing) Put(backlog.Item) (backlog.Item, error) { return nil, fs.ErrNotExist }

func TestUpdateItemGoneBeforeTheSaveIsUnknown(t *testing.T) {
	updated, err := usecases.NewUpdateItemUseCase(vanishing{two()}).Execute(usecases.UpdateItemInput{ID: "001-a"})
	if err != nil || updated.Refusal != backlog.Unknown {
		t.Errorf("Execute() = %+v, %v, want the unknown-item refusal", updated, err)
	}
}
