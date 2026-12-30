package data

import (
	"context"
	"maps"
	"strconv"
	"sync"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// Shift implements lanes.Shift for the workers that this process runs.
type Shift struct {
	mu   sync.Mutex
	on   map[place]*work
	held map[place]*sync.Mutex
	// visits counts those there ever were, to name them.
	visits int
	// changed is closed when a place may be free.
	changed chan struct{}
}

// atOnce is how many workers work at a time, of all projects together.
const atOnce = 3

type place struct {
	project lanes.Project
	id      string
}

type work struct {
	ctx  context.Context
	stop context.CancelFunc
	// n is of its sandbox, and 0 while it waits for its turn.
	n     int
	visit bool
	rung  chan struct{}
	ended chan struct{}
	// before is the work of the same worker that is not all over yet, or nil.
	before *work
}

func (s *Shift) begin(ctx context.Context, at place) *work {
	if s.on == nil {
		s.on = map[place]*work{}
	}
	ctx, stop := context.WithCancel(ctx)
	its := &work{ctx: ctx, stop: stop, rung: make(chan struct{}, 1), ended: make(chan struct{})}
	s.on[at] = its
	return its
}

// room gives its the first sandbox of the project that nobody has.
func (s *Shift) room(at place, its *work) {
	taken := map[int]bool{}
	for other, theirs := range s.on {
		if other.project == at.project {
			taken[theirs.n] = true
		}
	}
	its.n = 1
	for taken[its.n] {
		its.n++
	}
}

func (s *Shift) turn(at place, its *work) lanes.Turn {
	turn := lanes.Turn{Ctx: its.ctx, Rung: its.rung, End: func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		its.stop()
		maps.DeleteFunc(s.on, func(_ place, other *work) bool { return other == its })
		close(its.ended)
		if s.changed != nil {
			close(s.changed)
			s.changed = nil
		}
	}}
	if its.n > 0 {
		turn.Sandbox = at.project.Sandbox(its.n)
	}
	return turn
}

// Begin implements lanes.Shift.
func (s *Shift) Begin(project lanes.Project, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := place{project, id}
	before := s.on[at]
	if before != nil { // it has its sandbox until it ended
		s.on[place{project, id + " before"}] = before
	}
	s.begin(context.Background(), at).before = before
}

// Hold implements lanes.Shift.
func (s *Shift) Hold(project lanes.Project, id string) func() {
	s.mu.Lock()
	if s.held == nil {
		s.held = map[place]*sync.Mutex{}
	}
	at := place{project, id}
	if s.held[at] == nil {
		s.held[at] = &sync.Mutex{}
	}
	one := s.held[at]
	s.mu.Unlock()
	one.Lock()
	return one.Unlock
}

// busy counts the workers that have a sandbox.
func (s *Shift) busy() (busy int) {
	for _, its := range s.on {
		if its.n > 0 && !its.visit {
			busy++
		}
	}
	return busy
}

// Full implements lanes.Shift.
func (s *Shift) Full() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy() >= atOnce
}

// Work implements lanes.Shift.
func (s *Shift) Work(project lanes.Project, id string) lanes.Turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := place{project, id}
	its := s.on[at]
	if before := its.before; before != nil {
		s.mu.Unlock()
		<-before.ended
		s.mu.Lock()
	}
	for s.busy() >= atOnce && its.ctx.Err() == nil {
		if s.changed == nil {
			s.changed = make(chan struct{})
		}
		changed := s.changed
		s.mu.Unlock()
		select {
		case <-changed:
		case <-its.ctx.Done():
		}
		s.mu.Lock()
	}
	if its.ctx.Err() == nil {
		s.room(at, its)
	}
	return s.turn(at, its)
}

// Visit implements lanes.Shift.
func (s *Shift) Visit(ctx context.Context, project lanes.Project) lanes.Turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.visits++
	at := place{project, "visit " + strconv.Itoa(s.visits)}
	its := s.begin(ctx, at)
	its.visit = true
	s.room(at, its)
	return s.turn(at, its)
}

// Ring implements lanes.Shift.
func (s *Shift) Ring(project lanes.Project, id string) {
	for _, its := range s.these(project, id) {
		ring(its.rung)
	}
}

// Sandbox implements lanes.Shift.
func (s *Shift) Sandbox(project lanes.Project, id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if its := s.on[place{project, id}]; its != nil && its.n > 0 {
		return project.Sandbox(its.n)
	}
	return ""
}

// On implements lanes.Shift.
func (s *Shift) On(project lanes.Project, id string) bool { return len(s.these(project, id)) > 0 }

// End implements lanes.Shift.
func (s *Shift) End(project lanes.Project, id string) {
	these := s.these(project, id)
	for _, its := range these {
		its.stop()
	}
	for _, its := range these {
		<-its.ended
	}
}

func (s *Shift) these(project lanes.Project, id string) []*work {
	s.mu.Lock()
	defer s.mu.Unlock()
	var these []*work
	for at, its := range s.on {
		if (project == lanes.Project{} || at.project == project) && (id == "" || at.id == id) {
			these = append(these, its)
		}
	}
	return these
}
