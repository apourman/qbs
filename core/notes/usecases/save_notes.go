package usecases

import (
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
// targets too, and one place or project that fails stops no other.
func (u SaveNotesUseCase) Execute() error {
	u.saving.Lock()
	defer u.saving.Unlock()
	targets, err := u.targets.Targets()
	if err != nil {
		return err
	}
	var rounds []*round
	for _, place := range notes.SavingPlaces {
		if r := u.begin(place, targets[place]); r != nil {
			rounds = append(rounds, r)
		}
	}
	if len(rounds) == 0 {
		return nil
	}
	copies, failed := u.copies.Copies()
	for _, copy := range copies {
		u.save(copy, rounds)
	}
	errs := []error{failed}
	for _, r := range rounds {
		fault := errors.Join(r.fault, failed)
		errs = append(errs, r.fault, u.targets.Change(r.place, func(t notes.Target) notes.Target {
			if t.Off || r.repository != "" && t.Repository != r.repository {
				return t // the user changed it meanwhile
			}
			if !r.saved.IsZero() {
				t.Saved = r.saved
			}
			if fault == nil {
				return t.Works()
			}
			not := shared.NotSent{Why: shared.OtherReason}
			errors.As(fault, &not)
			return t.Fails(fault.Error(), not.Why, time.Now())
		}))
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
		return &round{place: place, stuck: true, fault: err}
	}
	r := &round{place: place, server: server, here: here, repository: target.Repository}
	if target.Repository != "" && target.Server == server {
		return r
	}
	// A Forgejo on this computer needs no word of the user's, since nothing leaves it.
	if place != notes.InForgejo || !here {
		return nil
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
func (u SaveNotesUseCase) save(copy notes.Copy, rounds []*round) {
	choice, unknown := copy.Choice()
	commit, built := "", false
	for _, r := range rounds {
		if r.stuck || !r.here && unknown == nil && choice != notes.Online {
			continue
		}
		var err error
		if !r.here {
			err = unknown
		}
		if err == nil && !built {
			commit, err = copy.Build()
			built = err == nil
		}
		if err == nil && commit != "" && u.still(copy, r) {
			err = u.send(copy, r, commit)
		}
		if err == nil {
			continue
		}
		if r.fault == nil {
			r.fault = err
		}
		var not shared.NotSent
		r.stuck = errors.As(err, &not) && not.Why != shared.BranchGone && not.Why != shared.BranchChanged
	}
}

// still reports whether the user has not changed their mind since the save began, which can take
// minutes.
func (u SaveNotesUseCase) still(copy notes.Copy, r *round) bool {
	targets, err := u.targets.Targets()
	if err != nil || targets[r.place].Off || targets[r.place].Repository != r.repository {
		return false
	}
	choice, err := copy.Choice()
	return r.here || err == nil && choice == notes.Online
}

func (u SaveNotesUseCase) send(copy notes.Copy, r *round, commit string) error {
	sent, err := copy.Sent(r.place)
	if err != nil {
		return err
	}
	if sent.Server != r.server || sent.Repository != r.repository {
		sent = notes.Sent{Server: r.server, Repository: r.repository, Branch: notes.Branch(copy.Dir())}
	}
	if sent.Commit == commit {
		return nil
	}
	err = u.servers[r.place].Send(r.repository, shared.Parcel{Dir: copy.Dir(), Commit: commit, Branch: sent.Branch, Last: sent.Commit})
	var not shared.NotSent
	if errors.As(err, &not) && (not.Why == shared.BranchGone || not.Why == shared.BranchChanged) {
		sent.Stuck = not.Why
		return errors.Join(err, copy.Remember(r.place, sent))
	}
	if err != nil {
		return err
	}
	r.saved = time.Now()
	sent.Commit, sent.At, sent.Stuck = commit, r.saved, ""
	return copy.Remember(r.place, sent)
}
