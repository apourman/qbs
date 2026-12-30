package data

import (
	"context"
	"sync"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// Shift implements lanes.Shift for the workers that this process runs.
type Shift struct {
	mu sync.Mutex
	on map[place]*work
}

type place struct {
	project lanes.Project
	id      string
}

type work struct {
	ctx   context.Context
	stop  context.CancelFunc
	n     int // of its sandbox
	ended chan struct{}
}

// Begin implements lanes.Shift.
func (s *Shift) Begin(project lanes.Project, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on == nil {
		s.on = map[place]*work{}
	}
	taken := map[int]bool{}
	for at, other := range s.on {
		if at.project == project {
			taken[other.n] = true
		}
	}
	n := 1
	for taken[n] {
		n++
	}
	ctx, stop := context.WithCancel(context.Background())
	s.on[place{project, id}] = &work{ctx, stop, n, make(chan struct{})}
}

// Work implements lanes.Shift.
func (s *Shift) Work(project lanes.Project, id string) (context.Context, string, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := place{project, id}
	its := s.on[at]
	return its.ctx, project.Sandbox(its.n), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		its.stop()
		delete(s.on, at)
		close(its.ended)
	}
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
