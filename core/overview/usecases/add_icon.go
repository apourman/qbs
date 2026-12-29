package usecases

import (
	"errors"
	"fmt"

	overview "github.com/apourman/qbs/core/overview/domain"
	shared "github.com/apourman/qbs/core/shared/domain"
)

// AddIconUseCase adds an icon that opens the app in a window of its own.
type AddIconUseCase struct {
	desktop  overview.Desktop
	releases shared.Releases
	version  string
}

// NewAddIconUseCase returns the use case over desktop, and over releases for the window
// that belongs to qbs version.
func NewAddIconUseCase(desktop overview.Desktop, releases shared.Releases, version string) AddIconUseCase {
	return AddIconUseCase{desktop, releases, version}
}

// AddIconOutput is where the icon is, and why it opens a window of a browser although
// qbs has one of its own here, or nil.
type AddIconOutput struct {
	Where    string
	NoWindow error
}

// Execute adds the icon for folder. Where qbs has a window of its own, it installs that one
// first. It changes nothing when that window is not what the release lists.
func (u AddIconUseCase) Execute(folder string) (AddIconOutput, error) {
	var noWindow error
	if processor, ok := u.desktop.OwnWindowRuns(); ok {
		where, err := u.addWindowIcon(processor, folder)
		var wrong shared.ChecksumError
		if errors.As(err, &wrong) {
			return AddIconOutput{}, fmt.Errorf("nothing was installed, and the icon is as it was: %w", err)
		}
		if err == nil {
			return AddIconOutput{Where: where}, nil
		}
		noWindow = err
	}
	where, err := u.desktop.AddIcon("app", "--from-icon", folder)
	return AddIconOutput{where, noWindow}, err
}

func (u AddIconUseCase) addWindowIcon(processor, folder string) (string, error) {
	file, err := overview.WindowFile(u.version, processor)
	if err != nil {
		return "", err
	}
	program, err := shared.DownloadChecked(u.releases, u.version, file)
	if err != nil {
		return "", err
	}
	return u.desktop.AddWindowIcon(program, u.version, folder)
}
