package usecases

import (
	"context"
	"errors"
	"sync"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// SaveNotesUseCase saves what changed in the notes in Forgejo and on GitHub, where the user has
// them. On GitHub, and on a Forgejo of another computer, it saves only the projects that the
// user said yes to.
type SaveNotesUseCase struct {
	copies  notes.Copies
	servers map[notes.SavingPlace]notes.Server
	targets notes.Targets
	// saving lets one save happen at a time.
	saving sync.Locker
}

// NewSaveNotesUseCase returns the use case over copies, servers and targets.
func NewSaveNotesUseCase(copies notes.Copies, servers map[notes.SavingPlace]notes.Server, targets notes.Targets, saving sync.Locker) SaveNotesUseCase {
	return SaveNotesUseCase{copies, servers, targets, saving}
}

// round is how saving in one place goes this time.
type round struct {
	place      notes.SavingPlace
	server     string
	here       bool
	repository string
	// stuck says that nothing more can be saved there now.
	stuck bool
	saved time.Time
	fault error
}

// Execute asks a server nothing while there is nothing new for it. What goes wrong is in the
// targets too, and one place or project that fails stops no other. When ctx ends, it cuts off
// what it sends, which is no failure: the next save goes on from there.
func (u SaveNotesUseCase) Execute(ctx context.Context) error {
	u.saving.Lock()
	defer u.saving.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	targets, err := u.targets.Targets()
	if err != nil {
		return err
	}
	var rounds []*round
	for _, place := range notes.SavingPlaces {
		if ctx.Err() != nil {
			break
		}
		if r := u.begin(place, targets[place]); r != nil {
			rounds = append(rounds, r)
		}
	}
	if len(rounds) == 0 {
		return nil
	}
	copies, failed := u.copies.Copies()
	for _, copy := range copies {
		if ctx.Err() != nil {
			break
		}
		u.save(ctx, copy, rounds)
	}
	ended := ctx.Err() != nil
	errs := []error{failed}
	for _, r := range rounds {
		fault := errors.Join(r.fault, failed)
		errs = append(errs, r.fault, u.targets.Change(r.place, func(t notes.Target) notes.Target {
			if t.Off || r.repository != "" && t.Repository != r.repository {
				return t // the user changed it meanwhile
			}
			t.Server = r.server
			if !r.saved.IsZero() {
				t.Saved = r.saved
			}
			if ended {
				return t
			}
			if fault == nil {
				return t.Works()
			}
			not := shared.NotSent{Why: shared.OtherReason}
			errors.As(fault, &not)
			return t.Fails(fault.Error(), not.Why, time.Now())
		}))
	}
	if ended {
		return nil
	}
	return errors.Join(errs...)
}

// begin returns nil when nothing is to be saved in place.
func (u SaveNotesUseCase) begin(place notes.SavingPlace, target notes.Target) *round {
	server, here, err := u.servers[place].Where()
	if target.Off {
		return nil
	}
	if server == "" || err != nil {
		if err == nil && place == notes.OnGitHub {
			err = notes.ErrNoGitHub
		}
		if err == nil || target.Repository == "" { // the user turned Forgejo off, or never had it
			return nil
		}
		return &round{place: place, server: target.Server, repository: target.Repository, stuck: true, fault: err}
	}
	if !target.On(place, server, here) {
		return nil
	}
	r := &round{place: place, server: server, here: here, repository: target.Repository}
	if target.Repository != "" && target.Server == server {
		return r
	}
	r.repository, _, r.fault = u.servers[place].Make(notes.SavedNotes)
	if r.fault == nil {
		r.fault = u.targets.Change(place, func(t notes.Target) notes.Target {
			return notes.Target{Server: server, Repository: r.repository, Off: t.Off}
		})
	}
	r.stuck = r.fault != nil
	return r
}

// save brings copy to each place that may have it.
func (u SaveNotesUseCase) save(ctx context.Context, copy notes.Copy, rounds []*round) {
	choice, unknown := copy.Choice()
	for _, r := range rounds {
		if ctx.Err() != nil || r.stuck || unknown == nil && !choice.Leaves(r.here) {
			continue
		}
		var err error
		if !r.here {
			err = unknown
		}
		if err == nil {
			err = u.bring(ctx, copy, r)
		}
		if err == nil {
			continue
		}
		if r.fault == nil {
			r.fault = err
		}
		var not shared.NotSent
		r.stuck = errors.As(err, &not) && !not.Why.OfBranch()
	}
}

// still reports whether the user has not changed their mind since the save began, which can take
// minutes.
func (u SaveNotesUseCase) still(copy notes.Copy, r *round) bool {
	targets, err := u.targets.Targets()
	if target := targets[r.place]; err != nil || target.Off || target.Repository != r.repository {
		return false
	}
	choice, err := copy.Choice()
	return r.here || err == nil && choice.Leaves(r.here)
}

// bring sends to the place what is new for it. What was made for another place, or did not
// arrive, is no part of it.
func (u SaveNotesUseCase) bring(ctx context.Context, copy notes.Copy, r *round) error {
	defer copy.Hold()()
	server := u.servers[r.place]
	sent, err := copy.Sent(r.place)
	if err != nil {
		return err
	}
	if sent.Server != r.server || sent.Repository != r.repository {
		sent = notes.Sent{Server: r.server, Repository: r.repository, Branch: notes.Branch(copy.Dir())}
	}
	parcel := shared.Parcel{Server: r.server, Dir: copy.Dir(), Branch: sent.Branch}
	if sent.Trying.Commit != "" { // qbs ended, or got no answer, while it was sent
		tip, err := server.Tip(ctx, r.repository, parcel)
		if err != nil {
			return err
		}
		if tip == sent.Trying.Commit {
			sent.Commit, sent.Of, sent.At = tip, sent.Trying.Of, time.Now()
			r.saved = sent.At
		}
		sent.Trying = notes.Made{}
		if err := copy.Remember(r.place, sent); err != nil {
			return err
		}
	}
	made, err := copy.Build(r.place, sent)
	if err != nil || made.Commit == sent.Commit || !u.still(copy, r) {
		return err
	}
	sent.Trying = made
	if err := copy.Remember(r.place, sent); err != nil {
		return err
	}
	parcel.Commit, parcel.Last = made.Commit, sent.Commit
	err = server.Send(ctx, r.repository, parcel)
	var not shared.NotSent
	if errors.As(err, &not) && not.Why.OfBranch() {
		sent.Trying, sent.Stuck = notes.Made{}, not.Why
		return errors.Join(err, copy.Remember(r.place, sent))
	}
	if err != nil {
		return err
	}
	r.saved = time.Now()
	sent.Commit, sent.Of, sent.At, sent.Trying, sent.Stuck = made.Commit, made.Of, r.saved, notes.Made{}, ""
	return copy.Remember(r.place, sent)
}
