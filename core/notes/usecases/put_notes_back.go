package usecases

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"time"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// PutNotesBackInput names notes that were saved, and the project here that gets them.
type PutNotesBackInput struct {
	// Project is "" for the notes of none.
	Project            string
	Place              notes.SavingPlace
	Repository, Branch string
	// Over has them take the place of notes that differ, for a project that came here just now.
	Over bool
}

// PutNotesBackUseCase brings notes back from a server that they were saved on.
type PutNotesBackUseCase struct {
	restores notes.Restores
	copies   notes.Copies
	servers  map[notes.SavingPlace]notes.SavedThere
}

// NewPutNotesBackUseCase returns the use case over restores, copies and servers.
func NewPutNotesBackUseCase(restores notes.Restores, copies notes.Copies, servers map[notes.SavingPlace]notes.SavedThere) PutNotesBackUseCase {
	return PutNotesBackUseCase{restores, copies, servers}
}

// Execute changes nothing there and sends nothing. Where the versions came along, a later save goes
// on in the same branch, once the user has turned that on here.
func (u PutNotesBackUseCase) Execute(ctx context.Context, in PutNotesBackInput) (notes.PutBack, error) {
	from, ok := u.servers[in.Place]
	if _, named := notes.SavedOf(in.Branch); !ok || !named {
		return notes.PutBack{}, errors.New(string(notes.NoSuchBranch))
	}
	server, _, err := from.Where()
	if err != nil {
		return notes.PutBack{}, err
	}
	repository, err := from.Find(path.Base(in.Repository))
	if server == "" || errors.Is(err, fs.ErrNotExist) {
		err = errors.New(string(notes.NoSuchRepository))
	}
	if err != nil {
		return notes.PutBack{}, err
	}
	done, err := u.restores.PutBack(in.Project, in.Over, func(dir string) (string, error) {
		return from.Bring(ctx, server, repository, in.Branch, dir)
	})
	if err != nil || !done.Versions {
		return done, err
	}
	copies, err := u.copies.Copies()
	for _, copy := range copies {
		if copy.Project() == in.Project {
			return done, copy.Remember(in.Place, notes.Sent{Server: server, Repository: repository, Branch: in.Branch, Commit: done.Commit, Of: done.Commit, At: time.Now()})
		}
	}
	return done, err
}
