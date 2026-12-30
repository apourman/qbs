package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// ReadKeyUseCase reads the key that keeps others on this computer out.
type ReadKeyUseCase struct{ keys overview.KeyStore }

// NewReadKeyUseCase returns the use case over keys.
func NewReadKeyUseCase(keys overview.KeyStore) ReadKeyUseCase { return ReadKeyUseCase{keys} }

// Execute returns the user's key.
func (u ReadKeyUseCase) Execute() (overview.Key, error) { return u.keys.Key() }
