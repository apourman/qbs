package presentation

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	forgejo "github.com/apourman/qbs/core/forgejo/usecases"
	workflows "github.com/apourman/qbs/core/workflows/usecases"
)

//go:embed forgejo.js
var forgejoScript []byte

// The use cases about the Forgejo that comes with qbs.
type (
	// ShowForgejo says how it is.
	ShowForgejo interface {
		Execute(ctx context.Context) (forgejo.ShownForgejo, error)
	}
	// StartForgejo sets it up and has qbs work with it.
	StartForgejo interface {
		Execute(ctx context.Context, in workflows.StartForgejoInput) (refusal string, err error)
	}
	// ReadForgejoPassword says how the user signs in to it.
	ReadForgejoPassword interface {
		Execute(ctx context.Context) (forgejo.ReadForgejoPasswordOutput, error)
	}
	// ChangeForgejoPassword gives the user's account another password.
	ChangeForgejoPassword interface {
		Execute(ctx context.Context, password string) (refusal string, err error)
	}
	// KeepForgejo has it running if qbs works with it. It runs again and again.
	KeepForgejo interface {
		Execute(ctx context.Context) error
	}
	// LeaveForgejo ends it when this qbs ends.
	LeaveForgejo interface {
		Execute(ctx context.Context) error
	}
	// HandOverForgejo leaves it to the qbs that takes the place of this one.
	HandOverForgejo interface{ Execute() }
)

// Starter starts that Forgejo for whoever asks, on Setup, for a new project or for one that
// there is, one at a time and never beside another thing that is done with sandboxes. Every
// page can follow it.
type Starter struct {
	startForgejo StartForgejo
	// now is how the start stands, and sandboxes what is done with those. kept is nil while no
	// page is served.
	now       sandboxing
	sandboxes *sandboxing
	kept      *keptForgejo
}

// NewStarter returns the starter that runs startForgejo.
func NewStarter(startForgejo StartForgejo) *Starter { return &Starter{startForgejo: startForgejo} }

// Execute starts it. Ending qbs gives it up, and waits until it has cleaned up.
func (s *Starter) Execute(ctx context.Context, in workflows.StartForgejoInput) (refusal string, err error) {
	if s.sandboxes != nil {
		if !s.sandboxes.begin("Starting") {
			return "Something else is being done with sandboxes. Try again when that is done.", nil
		}
		defer s.sandboxes.end("")
	}
	s.now.begin("Starting")
	defer func() {
		if err != nil {
			s.now.end(err.Error())
			return
		}
		s.now.end(refusal)
	}()
	if s.kept != nil {
		ctx = s.kept.running
		s.kept.starts.RLock()
		defer s.kept.starts.RUnlock()
	}
	report := in.Report
	in.Report = func(doing string) {
		if s.sandboxes != nil {
			s.sandboxes.report(doing)
		}
		s.now.report(doing)
		report(doing)
	}
	return s.startForgejo.Execute(ctx, in)
}

// ForgejoSetup is what the part of Setup about that Forgejo is wired to.
type ForgejoSetup struct {
	ShowForgejo           ShowForgejo
	StartForgejo          *Starter
	ReadForgejoPassword   ReadForgejoPassword
	ChangeForgejoPassword ChangeForgejoPassword
	KeepForgejo           KeepForgejo
	LeaveForgejo          LeaveForgejo
	HandOverForgejo       HandOverForgejo
	// kept is how it runs, or nil while no page is served.
	kept *keptForgejo
}

type forgejoView struct {
	// Address is "" until it was set up.
	Address   string `json:"address"`
	User      string `json:"user"`
	Connected bool   `json:"connected"`
	Running   bool   `json:"running"`
	// Own is the user's own Forgejo that qbs works with instead, or "".
	Own          string `json:"own"`
	MemoryMB     int    `json:"memoryMB"`
	MostMemoryMB int    `json:"mostMemoryMB"`
	Disk         int64  `json:"disk"`
	Version      string `json:"version"`
	// Held says which update did not work and why, or is null.
	Held *heldView `json:"held"`
	// Problem says why it does not run or nothing is known, or is "".
	Problem string `json:"problem"`
	// Doing is what a start or an update does now, or "", and Failed why the last start did not
	// work.
	Doing  string `json:"doing"`
	Failed string `json:"failed"`
}

type heldView struct {
	Version string `json:"version"`
	Why     string `json:"why"`
}

type passwordView struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Changed  bool   `json:"changed"`
}

// addForgejo adds the part of Setup about the Forgejo that comes with qbs to mux. It can make
// sandboxes ready, so nothing else is done about those meanwhile.
func addForgejo(mux *http.ServeMux, setup ForgejoSetup, sandboxes *sandboxing) {
	starting := setup.StartForgejo
	if starting != nil {
		starting.sandboxes, starting.kept = sandboxes, setup.kept
	}
	if setup.kept != nil {
		sandboxes.looking = &setup.kept.looking
	}
	mux.HandleFunc("GET /forgejo.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "text/javascript; charset=utf-8")
		_, _ = w.Write(forgejoScript)
	})
	mux.HandleFunc("GET /api/forgejo", func(w http.ResponseWriter, r *http.Request) {
		view := forgejoView{}
		if view.Doing, view.Failed = starting.now.now(); view.Doing != "" {
			web.Send(w, http.StatusOK, view)
			return
		}
		shown, err := setup.ShowForgejo.Execute(r.Context())
		if err != nil {
			view.Problem = err.Error()
		} else if shown.Connected && !shown.Running && setup.kept != nil {
			view.Problem = setup.kept.problem()
		}
		view.Address, view.User, view.Connected, view.Running, view.Own = shown.Address, shown.User, shown.Connected, shown.Running, shown.Own
		view.MemoryMB, view.MostMemoryMB, view.Disk = shown.Use.MemoryMB, shown.Use.MostMemoryMB, shown.Use.Disk
		view.Version = shown.Release.Version
		if shown.Release.Updating != "" {
			view.Doing = "Updating it to version " + shown.Release.Updating + ". What is saved in it is copied first"
		}
		if held := shown.Release.Held; held != nil {
			// What Forgejo itself said last is in its folder, for whoever looks into it.
			why, _, _ := strings.Cut(held.Why, " It last said:\n")
			view.Held = &heldView{held.Version, why}
		}
		web.Send(w, http.StatusOK, view)
	})
	// Like making sandboxes ready, it answers at the end and goes on when the page is closed.
	mux.HandleFunc("POST /api/forgejo/start", change(&sync.Mutex{}, func(struct{}) (string, error) {
		refusal, err := starting.Execute(context.Background(), workflows.StartForgejoInput{Report: func(string) {}})
		if err != nil {
			refusal = err.Error()
		}
		return refusal, nil
	}))
	mux.HandleFunc("GET /api/forgejo/password", func(w http.ResponseWriter, r *http.Request) {
		said, err := setup.ReadForgejoPassword.Execute(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("cache-control", "no-store")
		web.Send(w, http.StatusOK, passwordView(said))
	})
	mux.HandleFunc("POST /api/setup/forgejo-password", change(&sync.Mutex{}, func(body struct{ Password string }) (string, error) {
		return setup.ChangeForgejoPassword.Execute(context.Background(), body.Password)
	}))
}

// keptForgejo is the Forgejo that comes with qbs, as it runs beside this qbs.
type keptForgejo struct {
	leaveForgejo    LeaveForgejo
	handOverForgejo HandOverForgejo
	// replaced says that another qbs is in the place of this one, and has Forgejo.
	replaced *atomic.Bool
	// first is closed after the first look, and ended after the last.
	first, ended chan struct{}
	// again is told to look without waiting for the next time.
	again chan struct{}
	// running ends with stop, which leave calls.
	running context.Context
	stop    context.CancelFunc
	// looking is held by each look, and starts by each start from the page.
	looking sync.Mutex
	starts  sync.RWMutex
	mu      sync.Mutex
	said    string
	// giveUp ends the look that runs.
	giveUp context.CancelFunc
}

// keep has it running until leave, but not while this qbs is replaced. A look finds one that
// ended by itself, too.
func (f ForgejoSetup) keep(replaced *atomic.Bool) *keptForgejo {
	ctx, stop := context.WithCancel(context.Background())
	k := &keptForgejo{leaveForgejo: f.LeaveForgejo, handOverForgejo: f.HandOverForgejo, replaced: replaced, first: make(chan struct{}), ended: make(chan struct{}), again: make(chan struct{}, 1), running: ctx, stop: stop, giveUp: func() {}}
	go func() {
		defer close(k.ended)
		for look := 0; ctx.Err() == nil; look++ {
			problem := ""
			thisLook, giveUp := context.WithCancel(ctx)
			k.mu.Lock()
			k.giveUp = giveUp
			k.mu.Unlock()
			k.looking.Lock()
			if !replaced.Load() {
				if err := f.KeepForgejo.Execute(thisLook); err != nil {
					problem = err.Error()
				}
			}
			k.looking.Unlock()
			k.mu.Lock()
			if problem != "" && problem != k.said && thisLook.Err() == nil {
				log.Print("Forgejo does not run: ", problem)
			}
			k.said = problem
			k.mu.Unlock()
			giveUp()
			if look == 0 {
				close(k.first)
			}
			select {
			case <-ctx.Done():
			case <-k.again:
			case <-time.After(eachLook):
			}
		}
	}()
	return k
}

func (k *keptForgejo) problem() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.said
}

// wait has next answer once the first look is done, or it would say that Forgejo is broken
// while it starts.
func (k *keptForgejo) wait(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-k.first:
		case <-time.After(20 * time.Second):
		}
		next.ServeHTTP(w, r)
	}
}

// handOver lets go of Forgejo, which goes on running, once this qbs is replaced. If the other
// one cannot be started, the next look takes it back.
func (k *keptForgejo) handOver() {
	k.mu.Lock()
	k.giveUp()
	k.mu.Unlock()
	k.looking.Lock() // until a look that ran has cleaned up
	defer k.looking.Unlock()
	k.handOverForgejo.Execute()
}

// look has it looked after now, as when a qbs that was to take its place does not start and
// this one has let go of it.
func (k *keptForgejo) look() {
	select {
	case k.again <- struct{}{}:
	default: // it looks already
	}
}

// leave ends Forgejo with this qbs.
func (k *keptForgejo) leave() {
	k.stop()
	<-k.ended
	k.starts.Lock() // a start from the page has let go
	k.starts.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := k.leaveForgejo.Execute(ctx); err != nil {
		log.Print("Forgejo was not ended: ", err)
	}
}

// leaveOnSignal leaves too when somebody ends qbs from outside, such as with Ctrl+C. A second
// time ends qbs at once. before runs first. A qbs that is replaced leaves it to the other one,
// which hears of it too, and ends after that one.
func (k *keptForgejo) leaveOnSignal(before func()) {
	ends := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) { // nohup has a program go on
		ends = append(ends, syscall.SIGHUP)
	}
	told := make(chan os.Signal, 1)
	signal.Notify(told, ends...)
	go func() {
		why := <-told
		for k.replaced.Load() {
			why = <-told
		}
		signal.Reset(ends...)
		before()
		k.leave()
		code := 1
		if number, ok := why.(syscall.Signal); ok {
			code = 128 + int(number) // as a shell has it
		}
		os.Exit(code)
	}()
}
