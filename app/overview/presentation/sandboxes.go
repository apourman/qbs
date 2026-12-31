package presentation

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"sync"
	"time"

	web "github.com/apourman/qbs/app/shared/presentation"
	sandboxes "github.com/apourman/qbs/core/sandboxes/domain"
	making "github.com/apourman/qbs/core/sandboxes/usecases"
	shared "github.com/apourman/qbs/core/shared/domain"
)

//go:embed sandboxes.js
var sandboxesScript []byte

// The use cases about sandboxes.
type (
	// ShowSandboxes says how sandboxes are on this computer.
	ShowSandboxes interface {
		Execute(ctx context.Context) (making.ShownSandboxes, error)
	}
	// SetUpSandboxes makes them ready.
	SetUpSandboxes interface {
		Execute(ctx context.Context, input making.SetUpSandboxesInput) (refusal string, err error)
	}
	// RemoveSandboxes takes everything about them away.
	RemoveSandboxes interface {
		Execute(ctx context.Context) error
	}
	// ChangeSandboxSize changes what each new one gets.
	ChangeSandboxSize interface {
		Execute(size shared.SandboxSize) (refusal string, err error)
	}
)

// SandboxSetup is what the part of Setup about sandboxes is wired to.
type SandboxSetup struct {
	ShowSandboxes     ShowSandboxes
	SetUpSandboxes    SetUpSandboxes
	RemoveSandboxes   RemoveSandboxes
	ChangeSandboxSize ChangeSandboxSize
}

type sandboxesView struct {
	// Lacks is null when this computer can run sandboxes.
	Lacks *lacksView      `json:"lacks"`
	Ready sandboxes.Ready `json:"ready"`
	// Kept counts the sandboxes there are, Running those that run, and MemoryMB is what
	// those have together.
	Kept     int      `json:"kept"`
	Running  int      `json:"running"`
	MemoryMB int      `json:"memoryMB"`
	Disk     int64    `json:"disk"`
	Size     sizeView `json:"size"`
	// Problem says why nothing is known, or is "".
	Problem string `json:"problem"`
	// Doing is what a setup or a removal does now, or "", and Seconds since when.
	Doing   string `json:"doing"`
	Seconds int    `json:"seconds"`
	// Failed is why the last setup did not work, or "".
	Failed string `json:"failed"`
	// Left says what the last removal could not end, or is "".
	Left string `json:"left"`
}

type lacksView struct {
	What    string   `json:"what"`
	Steps   []string `json:"steps"`
	Command string   `json:"command"`
}

// sizeView is also what the page sends to change it, as its fields hold it.
type sizeView struct {
	Memory     int `json:"memory,string"`
	MostMemory int `json:"mostMemory,string"`
	Disk       int `json:"disk,string"`
}

// sandboxing is what every page of this qbs shows of a setup.
type sandboxing struct {
	SandboxSetup
	mu            sync.Mutex
	doing, failed string
	began         time.Time
	// left is of the last removal.
	left string
	// looking is held by each look after the Forgejo that comes with qbs, which would start it
	// among sandboxes that are being removed. It is nil where nothing looks.
	looking *sync.Mutex
}

// begin reports whether nothing else about sandboxes is being done.
func (s *sandboxing) begin(doing string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doing != "" {
		return false
	}
	s.doing, s.failed, s.left, s.began = doing, "", "", time.Now()
	return true
}

func (s *sandboxing) report(doing string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.doing = doing
}

func (s *sandboxing) end(failed string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.doing, s.failed = "", failed
}

func (s *sandboxing) now() (doing, failed string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.doing, s.failed
}

func (s *sandboxing) view(ctx context.Context) sandboxesView {
	view := sandboxesView{}
	s.mu.Lock()
	view.Doing, view.Failed, view.Left = s.doing, s.failed, s.left
	view.Seconds = int(time.Since(s.began).Seconds())
	s.mu.Unlock()
	if view.Doing != "" {
		return view // what there is changes under it
	}
	view.Seconds = 0
	shown, err := s.ShowSandboxes.Execute(ctx)
	if err != nil {
		view.Problem = err.Error()
	}
	if shown.Help.What != "" {
		view.Lacks = &lacksView{shown.Help.What, append([]string{}, shown.Help.Steps...), shown.Help.Command}
	}
	view.Ready, view.Kept, view.Running, view.Disk, view.Size = shown.Ready, shown.Kept, len(shown.Running), shown.Disk, sizeView(shown.Size)
	view.MemoryMB = shown.RunningMB
	return view
}

// addSandboxes adds the part of Setup about sandboxes to mux, and returns what is done there.
func addSandboxes(mux *http.ServeMux, setup SandboxSetup) *sandboxing {
	doing := &sandboxing{SandboxSetup: setup}
	mux.HandleFunc("GET /sandboxes.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "text/javascript; charset=utf-8")
		_, _ = w.Write(sandboxesScript)
	})
	mux.HandleFunc("GET /api/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		web.Send(w, http.StatusOK, doing.view(r.Context()))
	})
	// Both answer at the end, so that a qbs that is told to stop or to restart waits for them.
	// They go on when the page is closed, and any page can follow them meanwhile.
	mux.HandleFunc("POST /api/sandboxes/setup", change(&sync.Mutex{}, func(struct{}) (string, error) {
		if !doing.begin("Starting") {
			return "", nil
		}
		refusal, err := doing.SetUpSandboxes.Execute(context.Background(), making.SetUpSandboxesInput{Report: doing.report})
		if err != nil {
			refusal = err.Error()
		}
		doing.end(refusal)
		return refusal, nil
	}))
	mux.HandleFunc("POST /api/setup/remove-sandboxes", change(&sync.Mutex{}, func(struct{}) (string, error) {
		if !doing.begin("Removing sandboxes") {
			return "Sandboxes are being made ready. Remove them when that is done.", nil
		}
		defer doing.end("")
		if doing.looking != nil {
			doing.looking.Lock()
			defer doing.looking.Unlock()
		}
		err := doing.RemoveSandboxes.Execute(context.Background())
		if left, ok := errors.AsType[sandboxes.Unended](err); ok {
			doing.mu.Lock()
			defer doing.mu.Unlock()
			doing.left = left.Error()
			return "", nil
		}
		if err != nil {
			return err.Error(), nil
		}
		return "", nil
	}))
	mux.HandleFunc("POST /api/setup/sandbox-size", change(&sync.Mutex{}, func(size sizeView) (string, error) {
		return doing.ChangeSandboxSize.Execute(shared.SandboxSize(size))
	}))
	return doing
}
