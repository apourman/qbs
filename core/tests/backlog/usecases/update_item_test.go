package usecases_test

import (
	"errors"
	"io/fs"
	"testing"

	backlog "github.com/apourman/qbs/core/backlog/domain"
	"github.com/apourman/qbs/core/backlog/usecases"
)

// lane keeps every item from being done for one reason, or for none.
type lane backlog.Refusal

func (l lane) Execute(string) (backlog.Refusal, error) { return backlog.Refusal(l), nil }

type brokenLane struct{}

func (brokenLane) Execute(string) (backlog.Refusal, error) { return "", errors.New("unreadable") }

func TestAnItemIsNotDoneBeforeItsLaneSaysSo(t *testing.T) {
	for name, c := range map[string]struct {
		was     string
		changes backlog.Item
		want    backlog.Refusal
	}{
		"done":                         {"open", backlog.Item{"status": "done"}, backlog.Unchecked},
		"done, with spaces":            {"open", backlog.Item{"status": " done\n"}, backlog.Unchecked},
		"done, in a field like status": {"open", backlog.Item{"status ": "done"}, backlog.Unchecked},
		"done, inside another field":   {"open", backlog.Item{"x\nstatus": "done"}, backlog.BadField},
		"done, as a name":              {"open", backlog.Item{"status: done\nx": "y"}, backlog.BadField},
		"something else":               {"open", backlog.Item{"status": "dropped", "title": "B"}, ""},
		"it was done before":           {"done", backlog.Item{"status": "done", "title": "B"}, ""},
	} {
		s := two()
		s.items["001-a"]["status"] = c.was
		updated, err := usecases.NewUpdateItemUseCase(s, lane(backlog.Unchecked)).Execute(usecases.UpdateItemInput{ID: "001-a", Changes: c.changes})
		if err != nil || updated.Refusal != c.want || (s.saved == 0) != (c.want != "") {
			t.Errorf("%s: %q, %v, saved %d times", name, updated.Refusal, err, s.saved)
		}
	}
	s := two()
	if _, err := usecases.NewUpdateItemUseCase(s, brokenLane{}).Execute(usecases.UpdateItemInput{ID: "001-a", Changes: backlog.Item{"status": "done"}}); err == nil || s.saved != 0 {
		t.Errorf("with a lane that cannot be read: %v, saved %d times", err, s.saved)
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
		updated, err := usecases.NewUpdateItemUseCase(s, lane("")).Execute(usecases.UpdateItemInput{ID: c.id, Changes: c.changes})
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
	updated, err := usecases.NewUpdateItemUseCase(s, lane("")).Execute(usecases.UpdateItemInput{ID: "001-a"})
	if err != s.err || updated.Refusal != "" || s.saved != 0 {
		t.Errorf("Execute() = %+v, %v, want the failure and nothing saved", updated, err)
	}
}

// vanishing is a store whose item goes before it is saved.
type vanishing struct{ *store }

func (vanishing) Put(backlog.Item) (backlog.Item, error) { return nil, fs.ErrNotExist }

func TestUpdateItemGoneBeforeTheSaveIsUnknown(t *testing.T) {
	updated, err := usecases.NewUpdateItemUseCase(vanishing{two()}, lane("")).Execute(usecases.UpdateItemInput{ID: "001-a"})
	if err != nil || updated.Refusal != backlog.Unknown {
		t.Errorf("Execute() = %+v, %v, want the unknown-item refusal", updated, err)
	}
}
