package presentation

import (
	"sync"
	"time"

	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

// UpdateEverything updates qbs and all that it installed.
type UpdateEverything interface {
	Execute(workflows.UpdateEverythingInput) workflows.UpdatedEverything
}

// updateView is the update that runs, or how the last one of this qbs ended.
type updateView struct {
	// Button says whether the user can start one on the page.
	Button bool `json:"button"`
	Busy   bool `json:"busy"`
	// Doing says what it does now, or is "" while it waits for its turn.
	Doing string `json:"doing"`
	// Ended is null until one has ended, and the rest then says nothing.
	Ended   *time.Time `json:"ended"`
	Refusal string     `json:"refusal"`
	Lines   []string   `json:"lines"`
	Failed  bool       `json:"failed"`
}

// updating runs one update at a time, apart from the page that asked for it, which can be
// closed meanwhile.
type updating struct {
	updateEverything UpdateEverything
	// changing is held by whatever changes something, so an update waits for it.
	changing sync.Locker
	running  sync.WaitGroup
	mu       sync.Mutex
	now      updateView
}

// start begins an update to version, unless one runs already.
func (u *updating) start(version string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.now.Busy {
		return
	}
	u.now = updateView{Busy: true, Lines: []string{}}
	u.running.Go(func() {
		u.changing.Lock()
		defer u.changing.Unlock()
		done := u.updateEverything.Execute(workflows.UpdateEverythingInput{Version: version, Report: u.report})
		ended := time.Now()
		u.mu.Lock()
		defer u.mu.Unlock()
		u.now = updateView{Ended: &ended, Refusal: done.Refusal, Lines: append([]string{}, done.Lines...), Failed: done.Failed}
	})
}

func (u *updating) report(doing string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.now.Doing = doing
}

func (u *updating) view() updateView {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.now
}
