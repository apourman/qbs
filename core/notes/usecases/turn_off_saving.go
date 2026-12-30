package usecases

import notes "github.com/apourman/qbs/core/notes/domain"

// TurnOffSavingUseCase stops saving the notes in one place.
type TurnOffSavingUseCase struct{ targets notes.Targets }

// NewTurnOffSavingUseCase returns the use case over targets.
func NewTurnOffSavingUseCase(targets notes.Targets) TurnOffSavingUseCase {
	return TurnOffSavingUseCase{targets}
}

// Execute leaves what was saved there as it is.
func (u TurnOffSavingUseCase) Execute(place notes.SavingPlace) (notes.Refusal, error) {
	if place != notes.InForgejo && place != notes.OnGitHub {
		return notes.NoSuchPlace, nil
	}
	return "", u.targets.Change(place, func(t notes.Target) notes.Target {
		t = t.Works()
		t.Off = true
		return t
	})
}
