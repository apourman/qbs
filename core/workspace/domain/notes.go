package domain

import shared "github.com/apourman/qbs/core/shared/domain"

// FindNotes says where the notes of the project at root are, which another feature
// decides.
type FindNotes interface {
	Execute(root string) (shared.Notes, error)
}
