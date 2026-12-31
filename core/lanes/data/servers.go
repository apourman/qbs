package data

import (
	"context"
	"sync"

	lanes "github.com/apourman/qbs/core/lanes/domain"
)

// Servers implements lanes.Servers for the projects that this process serves.
type Servers struct {
	mu sync.Mutex
	on map[lanes.Project]*server
}

type server struct {
	stop    context.CancelFunc
	changed chan struct{}
	ended   chan struct{}
	state   lanes.ServingState
	note    string
}

// Begin implements lanes.Servers.
func (s *Servers) Begin(project lanes.Project) lanes.Server {
	ctx, stop := context.WithCancel(context.Background())
	its := &server{stop: stop, changed: make(chan struct{}, 1), ended: make(chan struct{}), state: lanes.Starting}
	s.mu.Lock()
	before := s.on[project]
	if s.on == nil {
		s.on = map[lanes.Project]*server{}
	}
	s.on[project] = its
	s.mu.Unlock()
	if before != nil {
		before.stop()
		<-before.ended
	}
	return lanes.Server{
		Ctx: ctx, Changed: its.changed,
		Report: func(state lanes.ServingState, note string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			its.state, its.note = state, note
		},
		End: func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			stop()
			if s.on[project] == its {
				delete(s.on, project)
			}
			close(its.ended)
		},
	}
}

// Changed implements lanes.Servers.
func (s *Servers) Changed(project lanes.Project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if its := s.on[project]; its != nil {
		ring(its.changed)
	}
}

// End implements lanes.Servers.
func (s *Servers) End(project lanes.Project) {
	s.mu.Lock()
	its := s.on[project]
	s.mu.Unlock()
	if its != nil {
		its.stop()
		<-its.ended
	}
}

// Close implements lanes.Servers.
func (s *Servers) Close() {
	s.mu.Lock()
	var all []*server
	for _, its := range s.on {
		all = append(all, its)
	}
	s.mu.Unlock()
	for _, its := range all {
		its.stop()
	}
	for _, its := range all {
		<-its.ended
	}
}

// Now implements lanes.Servers.
func (s *Servers) Now(project lanes.Project) (lanes.ServingState, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	its := s.on[project]
	if its == nil {
		return "", "", false
	}
	return its.state, its.note, true
}
