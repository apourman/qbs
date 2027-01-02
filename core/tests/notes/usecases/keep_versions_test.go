package usecases_test

import (
	"errors"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

// looked is the History of a project that says what was asked of it.
type looked struct {
	notes.History
	kept, tidied bool
	fails        error
}

func (l *looked) KeepAll() ([]notes.Large, error) { l.kept = true; return nil, l.fails }
func (l *looked) Tidy() error                     { l.tidied = true; return nil }
func (l *looked) Deleted() ([]notes.Deleted, error) {
	if !l.kept {
		return nil, errors.New("not looked yet")
	}
	return []notes.Deleted{{Path: at}}, nil
}

// histories are those of several projects.
type histories struct {
	all  []notes.History
	kept []string
	// deleted is the project that a note was deleted of.
	deleted string
}

func (h histories) All() ([]notes.History, error)     { return h.all, nil }
func (h histories) Kept() ([]string, error)           { return h.kept, nil }
func (h histories) Deleted(name string) (bool, error) { return name == h.deleted, nil }

func TestAProjectThatFailsStopsNoOther(t *testing.T) {
	broken, other := &looked{fails: errors.New("no disk")}, &looked{}
	err := app.NewKeepVersionsUseCase(histories{all: []notes.History{broken, other}}).Execute(func() bool { return false })
	if !errors.Is(err, broken.fails) || !other.kept || !other.tidied {
		t.Error(err, other.kept, other.tidied)
	}
}

func TestAQbsThatLeavesBeginsNoOtherProject(t *testing.T) {
	first, other := &looked{}, &looked{}
	leaving := func() bool { return first.kept } // it is told to while the first is looked at
	err := app.NewKeepVersionsUseCase(histories{all: []notes.History{first, other}}).Execute(leaving)
	if err != nil || !first.tidied || other.kept {
		t.Error(err, first.tidied, other.kept)
	}
}
