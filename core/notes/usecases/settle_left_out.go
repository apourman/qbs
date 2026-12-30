package usecases

import (
	"errors"
	"slices"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// SettleLeftOutUseCase says what happens to a file that qbs did not save elsewhere.
type SettleLeftOutUseCase struct{ copies notes.Copies }

// NewSettleLeftOutUseCase returns the use case over copies.
func NewSettleLeftOutUseCase(copies notes.Copies) SettleLeftOutUseCase {
	return SettleLeftOutUseCase{copies}
}

// SettleLeftOutInput names the file at Path of a project, or of none when that is "".
type SettleLeftOutInput struct {
	Project, Path string
	// ID names what it held when the user looked. Something else needs another look.
	ID string
	// Save says that there is no key or password in it. Otherwise it stays here, and qbs no
	// longer asks about it.
	Save bool
}

// Execute sends nothing itself.
func (u SettleLeftOutUseCase) Execute(in SettleLeftOutInput) (notes.Refusal, error) {
	copies, err := u.copies.Copies()
	i := slices.IndexFunc(copies, func(c notes.Copy) bool { return c.Project() == in.Project })
	if i < 0 {
		return notes.NoSuchCopy, err
	}
	if err := copies[i].Settle(in.Path, in.ID, in.Save); errors.Is(err, notes.ErrChanged) {
		return notes.OtherNow, nil
	} else if err != nil {
		return "", err
	}
	_, err = copies[i].Build() // so that the page shows it at once
	return "", err
}
