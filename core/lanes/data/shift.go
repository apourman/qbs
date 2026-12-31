package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	lanes "github.com/apourman/qbs/core/lanes/domain"
	shared "github.com/apourman/qbs/core/shared/data"
)

// Shift implements lanes.Shift for the workers that this process runs.
type Shift struct {
	// Most returns how many workers work at a time, of all projects together. Without it that is
	// the usual number.
	Most func() (int, error)
	// Workers reads those of a project. A sandbox that one of them names holds work of it that is
	// not saved, so no other gets it.
	Workers func(lanes.Project) ([]lanes.Worker, error)
	// Locks has files for each folder of projects, one locked by each qbs that serves it. Without
	// it no qbs sees another.
	Locks string
	// served has the file that this one locks for each folder.
	served map[string]seat
	// closing frees the marks that say that this one is about to leave a folder.
	closing map[string]func()
	mu      sync.Mutex
	on      map[place]*work
	held    map[place]*sync.Mutex
	// visits counts those there ever were, to name them, and ended those whose work is over.
	visits, ended int
	// changed is closed when a place may be free.
	changed chan struct{}
	// queue has those that wait for their turn, the first one first.
	queue []*work
}

// seats is how many qbs can tell each other apart in one folder. One more goes unseen.
const seats = 8

type seat struct {
	n       int
	release func()
}

// before ends the id under which the earlier work of a worker is kept until it is all over.
const before = " before"

type place struct {
	project lanes.Project
	id      string
}

type work struct {
	ctx  context.Context
	stop context.CancelCauseFunc
	// n is of its sandbox, and 0 while it waits for its turn, and agent who works there.
	n       int
	agent   string
	problem error
	visit   bool
	rung    chan struct{}
	ended   chan struct{}
	// before is the work of the same worker that is not all over yet, or nil.
	before *work
}

func (s *Shift) begin(ctx context.Context, at place) *work {
	if s.on == nil {
		s.on = map[place]*work{}
	}
	ctx, stop := context.WithCancelCause(ctx)
	its := &work{ctx: ctx, stop: stop, rung: make(chan struct{}, 1), ended: make(chan struct{})}
	s.on[at] = its
	return its
}

// room gives its the first sandbox of the project and its agent that nobody has, and that holds no
// work of another. A worker whose work is still in one gets that. The caller holds mu.
func (s *Shift) room(at place, its *work) {
	unsaved, err := s.unsaved(at.project)
	if its.ctx.Err() != nil {
		return
	}
	if err != nil {
		its.problem = err
		return
	}
	taken := map[int]bool{}
	for other, theirs := range s.on {
		if other.project == at.project && theirs.agent == its.agent {
			taken[theirs.n] = true
		}
	}
	free := func(n int) bool {
		id := unsaved[at.project.SandboxOf(its.agent, n)]
		return !taken[n] && (id == "" || id == at.id)
	}
	for n := 1; n <= len(taken)+len(unsaved); n++ {
		if unsaved[at.project.SandboxOf(its.agent, n)] == at.id && free(n) {
			its.n = n
			return
		}
	}
	its.n = 1
	for !free(its.n) {
		its.n++
	}
}

// unsaved reads which sandboxes of project hold work, with mu free: whoever writes a worker may
// ask the shift. It reads again when some work ended meanwhile, which may have left some.
func (s *Shift) unsaved(project lanes.Project) (map[string]string, error) {
	for s.Workers != nil {
		ended := s.ended
		s.mu.Unlock()
		workers, err := s.Workers(project)
		s.mu.Lock()
		if ended == s.ended {
			return lanes.Held(workers), err
		}
	}
	return nil, nil
}

func (s *Shift) turn(at place, its *work) lanes.Turn {
	turn := lanes.Turn{Ctx: its.ctx, Rung: its.rung, Problem: its.problem, End: func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		its.stop(nil)
		maps.DeleteFunc(s.on, func(_ place, other *work) bool { return other == its })
		s.ended++
		close(its.ended)
		s.look()
	}}
	if its.n > 0 {
		turn.Sandbox = at.project.SandboxOf(its.agent, its.n)
	}
	return turn
}

// Begin implements lanes.Shift.
func (s *Shift) Begin(project lanes.Project, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := place{project, id}
	old := s.on[at]
	if old != nil { // it has its sandbox until it ended
		s.on[place{project, id + before}] = old
	}
	s.begin(context.Background(), at).before = old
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

// most is what Most says. One that cannot be read leaves the usual number.
func (s *Shift) most() int {
	if s.Most != nil {
		if most, err := s.Most(); err == nil {
			return most
		}
	}
	return lanes.UsualAtOnce
}

// Full implements lanes.Shift.
func (s *Shift) Full() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue) > 0 || s.busy() >= s.most()
}

// look has those that wait look again. The caller holds mu.
func (s *Shift) look() {
	if s.changed != nil {
		close(s.changed)
		s.changed = nil
	}
}

// Look implements lanes.Shift.
func (s *Shift) Look() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.look()
}

// Work implements lanes.Shift.
func (s *Shift) Work(project lanes.Project, id, agent string) lanes.Turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := place{project, id}
	its := s.on[at]
	its.agent = agent
	if before := its.before; before != nil {
		s.mu.Unlock()
		<-before.ended
		s.mu.Lock()
	}
	s.queue = append(s.queue, its)
	for (s.queue[0] != its || s.busy() >= s.most()) && its.ctx.Err() == nil {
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
	s.queue = slices.DeleteFunc(s.queue, func(other *work) bool { return other == its })
	s.look() // the next one may have room too
	return s.turn(at, its)
}

// Visit implements lanes.Shift.
func (s *Shift) Visit(ctx context.Context, project lanes.Project, agent string) lanes.Turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.visits++
	at := place{project, "visit " + strconv.Itoa(s.visits)}
	its := s.begin(ctx, at)
	its.visit, its.agent = true, agent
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
		return project.SandboxOf(its.agent, its.n)
	}
	return ""
}

// On implements lanes.Shift.
func (s *Shift) On(project lanes.Project, id string) bool { return len(s.these(project, id)) > 0 }

// End implements lanes.Shift.
func (s *Shift) End(project lanes.Project, id string) { s.end(s.these(project, id), nil) }

// Close implements lanes.Shift.
func (s *Shift) Close() {
	s.Closing()
	s.end(s.these(lanes.Project{}, ""), lanes.ErrClosing)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, mine := range s.served {
		mine.release()
	}
	for _, release := range s.closing { // only now, since the seats are free
		release()
	}
	s.served, s.closing = nil, nil
}

// Closing implements lanes.Shift.
func (s *Shift) Closing() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for folder := range s.served {
		if _, said := s.closing[folder]; said {
			continue
		}
		// Where another qbs is closing too, whoever waits for that one looks at the seats after.
		if release, busy := shared.TryHold(s.mark(folder)); !busy {
			if s.closing == nil {
				s.closing = map[string]func(){}
			}
			s.closing[folder] = release
		}
	}
}

// AwaitClosed implements lanes.Shift.
func (s *Shift) AwaitClosed(ctx context.Context, folder string) {
	folder = filepath.Clean(folder)
	for s.othersClose(folder) {
		select {
		case <-time.After(100 * time.Millisecond):
		case <-ctx.Done():
			return
		}
	}
}

func (s *Shift) othersClose(folder string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, mine := s.closing[folder]; mine || s.Locks == "" {
		return false
	}
	release, busy := shared.TryHold(s.mark(folder))
	if !busy {
		release()
	}
	return busy
}

// AtWork implements lanes.Shift.
func (s *Shift) AtWork() (workers int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for at, its := range s.on {
		if !its.visit && !strings.HasSuffix(at.id, before) {
			workers++
		}
	}
	return workers
}

// Serve implements lanes.Shift.
func (s *Shift) Serve(folder string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	folder = filepath.Clean(folder)
	if _, there := s.served[folder]; there || s.Locks == "" {
		return
	}
	for n := range seats {
		if release, busy := shared.TryHold(s.seat(folder, n)); !busy {
			if s.served == nil {
				s.served = map[string]seat{}
			}
			s.served[folder] = seat{n, release}
			return
		}
	}
}

// Elsewhere implements lanes.Shift.
func (s *Shift) Elsewhere(folder string) bool {
	s.mu.Lock() // or two looks of this one would take each other for another qbs
	defer s.mu.Unlock()
	folder = filepath.Clean(folder)
	if s.Locks == "" {
		return false
	}
	mine, served := s.served[folder]
	for n := range seats {
		if served && mine.n == n {
			continue
		}
		release, busy := shared.TryHold(s.seat(folder, n))
		if busy {
			return true
		}
		release()
	}
	return false
}

func (s *Shift) seat(folder string, n int) string { return s.lock(folder, strconv.Itoa(n)) }

func (s *Shift) mark(folder string) string { return s.lock(folder, "closing") }

func (s *Shift) lock(folder, name string) string {
	of := sha256.Sum256([]byte(folder))
	return filepath.Join(s.Locks, hex.EncodeToString(of[:]), name)
}

func (s *Shift) end(these []*work, why error) {
	for _, its := range these {
		its.stop(why)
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
