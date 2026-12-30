package presentation

import (
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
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
	// Restart is the version of the new qbs that can take over from this one now, or "".
	Restart string `json:"restart"`
}

// updating runs one update at a time, apart from the page that asked for it, which can be
// closed meanwhile.
type updating struct {
	updateEverything UpdateEverything
	// changing is held by whatever changes something, so an update waits for it.
	changing sync.Locker
	running  sync.WaitGroup
	// waits returns the version of a newer qbs that is in place and starts, or "".
	waits func() string
	// ticket lets one browser in to the qbs that takes over.
	ticket func() string
	// changes counts the requests that change something and are not done yet.
	changes atomic.Int64
	// restart is told to have the new qbs take over.
	restart chan struct{}

	mu  sync.Mutex
	now updateView
	// leaving counts the pages that wait for the new qbs.
	leaving int
}

// start begins an update to version, unless one runs already or the new qbs is about to take over.
func (u *updating) start(version string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.now.Busy || u.leaving > 0 {
		return
	}
	u.now = updateView{Busy: true, Lines: []string{}}
	u.running.Go(func() {
		u.changing.Lock()
		defer u.changing.Unlock()
		done := u.updateEverything.Execute(workflows.UpdateEverythingInput{Version: version, Report: u.report})
		restart := ""
		if done.Refusal == "" {
			restart = u.waits()
		}
		ended := time.Now()
		u.mu.Lock()
		defer u.mu.Unlock()
		u.now = updateView{Ended: &ended, Refusal: done.Refusal, Lines: append([]string{}, done.Lines...), Failed: done.Failed, Restart: restart}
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

// soon is within what time a page that follows an update asks for the new qbs.
const soon = 2 * time.Second

// busy reports whether an update runs, or the new qbs is about to take over.
func (u *updating) busy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.now.Busy || u.leaving > 0 || u.now.Restart != "" && !u.now.Failed && time.Since(*u.now.Ended) < soon
}

// counting has next answer, and counts what it still has to change. The wait of leave is no
// change.
func (u *updating) counting(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.URL.Path != "/api/restart" {
			u.changes.Add(1)
			defer u.changes.Add(-1)
		}
		next.ServeHTTP(w, r)
	})
}

// leave has the new qbs take over once nothing is being changed any more, which can take as
// long as making a project does. Only then it answers, with a ticket for the page that asked.
func (u *updating) leave(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body) // only then the context tells that the page has gone
	u.mu.Lock()
	if u.now.Busy || u.now.Restart == "" {
		u.mu.Unlock()
		web.Fail(w, http.StatusConflict, "no new qbs waits to start")
		return
	}
	u.leaving++
	u.mu.Unlock()
	for u.changes.Load() > 0 {
		select {
		case <-r.Context().Done():
			u.mu.Lock()
			u.leaving--
			u.mu.Unlock()
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
	web.Send(w, http.StatusOK, map[string]string{"ticket": u.ticket()})
	select {
	case u.restart <- struct{}{}:
	default: // another page asked too
	}
}

// stays says that the new qbs could not be started, so that this one goes on.
func (u *updating) stays() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.leaving, u.now.Restart = 0, ""
	select {
	case <-u.restart: // a second page asked, for the same start
	default:
	}
}
