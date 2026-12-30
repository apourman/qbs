package usecases

import notes "github.com/apourman/qbs/core/notes/domain"

// CompareVersionsInput names two versions. "" stands for no note.
type CompareVersionsInput struct{ From, To string }

// CompareVersionsUseCase shows what makes one version of another.
type CompareVersionsUseCase struct{ history notes.History }

// NewCompareVersionsUseCase returns the use case over history.
func NewCompareVersionsUseCase(history notes.History) CompareVersionsUseCase {
	return CompareVersionsUseCase{history}
}

// Execute returns the pieces that are the same, added and removed.
func (u CompareVersionsUseCase) Execute(input CompareVersionsInput) ([]notes.Change, notes.Refusal, error) {
	from, refusal, err := pastText(u.history, input.From)
	if refusal != "" || err != nil {
		return nil, refusal, err
	}
	to, refusal, err := pastText(u.history, input.To)
	switch {
	case refusal != "" || err != nil:
		return nil, refusal, err
	case input.From == "":
		return []notes.Change{{Kind: notes.Added, Text: to}}, "", nil
	case input.To == "":
		return []notes.Change{{Kind: notes.Removed, Text: from}}, "", nil
	}
	changes, err := u.history.Compare(input.From, input.To)
	return changes, "", err
}
