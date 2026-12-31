package presentation

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"sync"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	workers "github.com/apourman/qbs/core/lanes/usecases"
	projects "github.com/apourman/qbs/core/projects/domain"
)

//go:embed first.js
var firstScript []byte

// The use cases of the first start that no other page has.
type (
	// KeepFirstStart remembers how far it is.
	KeepFirstStart interface {
		Execute(projects.FirstStart) (refusal string, err error)
	}
	// SignInToAgent lets the user sign in to the agent. It takes as long as they do.
	SignInToAgent interface {
		Execute(ctx context.Context, in workers.SignInToAgentInput) (signedIn bool, err error)
	}
	// ShowSignIn says when they last did.
	ShowSignIn interface {
		Execute() (workers.ShownSignIn, error)
	}
)

// SignInWait is how long a sign-in waits for the user. It holds a sandbox meanwhile.
const SignInWait = 20 * time.Minute

// SigningIn has the user sign in to one agent, once at a time. Every page can follow it, and it
// goes on when the page that began it is closed.
type SigningIn struct {
	agent         string
	signInToAgent SignInToAgent
	showSignIn    ShowSignIn
	wait          time.Duration

	mu sync.Mutex
	// link is where the user signs in, once the agent's command said so, and failed why the last
	// try did not work.
	link, failed string
	// stop ends the one that runs, and is nil while none does. running is done when it is over.
	stop    context.CancelFunc
	running sync.WaitGroup
}

// NewSigningIn returns the one that runs signInToAgent for the agent called agent, and waits that long.
func NewSigningIn(agent string, signInToAgent SignInToAgent, showSignIn ShowSignIn, wait time.Duration) *SigningIn {
	return &SigningIn{agent: agent, signInToAgent: signInToAgent, showSignIn: showSignIn, wait: wait}
}

// agentSignInView is how the sign-in to the agent stands.
type agentSignInView struct {
	Agent string `json:"agent"`
	// At is when the user last signed in, or null.
	At     *time.Time `json:"at"`
	Doing  bool       `json:"doing"`
	Link   string     `json:"link"`
	Failed string     `json:"failed"`
}

func (s *SigningIn) view() (agentSignInView, error) {
	// Locked first: one that ends between the two would look like it never did.
	s.mu.Lock()
	defer s.mu.Unlock()
	shown, err := s.showSignIn.Execute()
	view := agentSignInView{Agent: s.agent, Doing: s.stop != nil, Link: s.link, Failed: s.failed}
	if !shown.At.IsZero() {
		view.At = &shown.At
	}
	return view, err
}

// begin starts one, unless one runs.
func (s *SigningIn) begin() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), s.wait)
	s.link, s.failed, s.stop = "", "", stop
	s.running.Go(func() {
		defer stop()
		signedIn, err := s.signInToAgent.Execute(ctx, workers.SignInToAgentInput{ShowLink: func(link string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.link = link
		}})
		s.mu.Lock()
		defer s.mu.Unlock()
		s.link, s.stop = "", nil
		switch {
		case signedIn && err == nil, errors.Is(ctx.Err(), context.Canceled): // the user gave up
		case ctx.Err() != nil:
			s.failed = "Nobody signed in for a while, so qbs stopped waiting."
		case err != nil:
			s.failed = err.Error()
		default:
			s.failed = "You are not signed in yet."
		}
	})
}

// leave gives up the one that runs, and returns once its sandbox is gone.
func (s *SigningIn) leave() {
	s.mu.Lock()
	if s.stop != nil {
		s.stop()
	}
	s.mu.Unlock()
	s.running.Wait()
}

// addFirst adds what the first start alone uses, and Setup's part about the sign-in, to mux.
func addFirst(mux *http.ServeMux, page Page) {
	mux.HandleFunc("GET /first.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "text/javascript; charset=utf-8")
		_, _ = w.Write(firstScript)
	})
	mux.HandleFunc("POST /api/setup/first-start", change(page.Changing, func(body struct{ State projects.FirstStart }) (string, error) {
		return page.KeepFirstStart.Execute(body.State)
	}))
	if len(page.SigningIn) == 0 {
		return
	}
	mux.HandleFunc("GET /api/sign-in", func(w http.ResponseWriter, _ *http.Request) {
		all := make([]agentSignInView, len(page.SigningIn))
		for i, one := range page.SigningIn {
			var err error
			if all[i], err = one.view(); err != nil {
				fail(w, err)
				return
			}
		}
		w.Header().Set("cache-control", "no-store")
		web.Send(w, http.StatusOK, all)
	})
	// Both answer at once, or qbs would not end before the user signed in. Without a name it is the
	// first agent, whom every chat needs.
	with := func(do func(*SigningIn)) http.HandlerFunc {
		return change(&sync.Mutex{}, func(body struct{ Agent string }) (string, error) {
			for _, one := range page.SigningIn {
				if body.Agent == "" || one.agent == body.Agent {
					do(one)
					return "", nil
				}
			}
			return "qbs knows no such agent.", nil
		})
	}
	mux.HandleFunc("POST /api/sign-in", with((*SigningIn).begin))
	mux.HandleFunc("POST /api/sign-in/stop", with((*SigningIn).leave))
}
