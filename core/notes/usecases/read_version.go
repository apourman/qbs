package usecases

import (
	"errors"
	"io/fs"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// ReadVersionUseCase reads what a note was.
type ReadVersionUseCase struct{ history notes.History }

// NewReadVersionUseCase returns the use case over history.
func NewReadVersionUseCase(history notes.History) ReadVersionUseCase {
	return ReadVersionUseCase{history}
}

// Execute returns the text of the version called id.
func (u ReadVersionUseCase) Execute(id string) (string, notes.Refusal, error) {
	return pastText(u.history, id)
}

// pastText reads the text called id. That of "", which stands for no note, is empty.
func pastText(history notes.History, id string) (string, notes.Refusal, error) {
	if id == "" {
		return "", "", nil
	}
	content, err := history.Read(id)
	if errors.Is(err, fs.ErrNotExist) {
		return "", notes.NoSuchPast, nil
	}
	if err != nil {
		return "", "", err
	}
	text, ok := notes.Shown(content)
	if !ok {
		return "", notes.PastNotText, nil
	}
	return text, "", nil
}
