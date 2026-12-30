package usecases

import (
	"path"
	"sync"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// BeginSavingAgainUseCase goes on where somebody deleted or changed what qbs had saved.
type BeginSavingAgainUseCase struct {
	copies  notes.Copies
	servers map[notes.Place]notes.Server
	targets notes.Targets
	// saving is held by each save too.
	saving sync.Locker
}

// NewBeginSavingAgainUseCase returns the use case over copies, servers and targets.
func NewBeginSavingAgainUseCase(copies notes.Copies, servers map[notes.Place]notes.Server, targets notes.Targets, saving sync.Locker) BeginSavingAgainUseCase {
	return BeginSavingAgainUseCase{copies, servers, targets, saving}
}

// Execute makes a repository that is gone anew. It changes nothing that is there: what
// somebody else changed stays, and all goes to new branches beside it. The next save sends it.
func (u BeginSavingAgainUseCase) Execute(place notes.Place) (notes.Refusal, error) {
	u.saving.Lock()
	defer u.saving.Unlock()
	targets, err := u.targets.Targets()
	if err != nil {
		return "", err
	}
	target := targets[place]
	if target.Repository == "" || target.Off {
		return notes.NotSavedYet, nil
	}
	repository, made, err := u.servers[place].Make(path.Base(target.Repository))
	if err != nil {
		return notes.Refusal(err.Error()), nil
	}
	copies, err := u.copies.Copies()
	if err != nil {
		return "", err
	}
	for _, copy := range copies {
		sent, err := copy.Sent(place)
		if err != nil {
			return "", err
		}
		if sent.Branch == "" {
			continue
		}
		if made || sent.Stuck != "" || sent.Repository != repository {
			sent.Commit = "" // so a branch that is not there is no surprise
		}
		if sent.Stuck == shared.BranchChanged {
			sent.Branch = sent.Next()
		}
		sent.Repository, sent.Stuck = repository, ""
		if err := copy.Remember(place, sent); err != nil {
			return "", err
		}
	}
	return "", u.targets.Change(place, func(t notes.Target) notes.Target {
		t.Repository = repository
		return t.Works()
	})
}
