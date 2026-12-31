package usecases

import projects "github.com/apourman/qbs/core/projects/domain"

// KeepFirstStartUseCase remembers how far somebody new is with setting qbs up.
type KeepFirstStartUseCase struct{ settings projects.SettingsStore }

// NewKeepFirstStartUseCase returns the use case over settings.
func NewKeepFirstStartUseCase(settings projects.SettingsStore) KeepFirstStartUseCase {
	return KeepFirstStartUseCase{settings}
}

// Execute returns why it was refused, or "".
func (u KeepFirstStartUseCase) Execute(start projects.FirstStart) (refusal string, err error) {
	if refusal := start.Refusal(); refusal != "" {
		return refusal, nil
	}
	settings, err := u.settings.Settings()
	if err != nil {
		return "", err
	}
	settings.FirstStart = start
	return "", u.settings.Save(settings)
}
