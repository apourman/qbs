package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// ChooseCodeHomeUseCase keeps where the user wants the code of new projects to live.
type ChooseCodeHomeUseCase struct{ settings projects.SettingsStore }

// NewChooseCodeHomeUseCase returns the use case over settings.
func NewChooseCodeHomeUseCase(settings projects.SettingsStore) ChooseCodeHomeUseCase {
	return ChooseCodeHomeUseCase{settings}
}

// Execute returns why home was refused, or "".
func (u ChooseCodeHomeUseCase) Execute(home projects.CodeHome) (refusal string, err error) {
	if refusal := home.ChoiceRefusal(); refusal != "" {
		return refusal, nil
	}
	settings, err := u.settings.Settings()
	if err != nil {
		return "", err
	}
	settings.Code = home
	return "", u.settings.Save(settings)
}
