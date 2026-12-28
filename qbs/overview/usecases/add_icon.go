package usecases

import overview "github.com/apourman/qbs/qbs/overview/domain"

// AddIconUseCase adds an icon that opens the app in a window of its own.
type AddIconUseCase struct{ desktop overview.Desktop }

// NewAddIconUseCase returns the use case over desktop.
func NewAddIconUseCase(desktop overview.Desktop) AddIconUseCase { return AddIconUseCase{desktop} }

// Execute returns where the icon for folder is.
func (u AddIconUseCase) Execute(folder string) (string, error) {
	return u.desktop.AddIcon("app", "--from-icon", folder)
}
