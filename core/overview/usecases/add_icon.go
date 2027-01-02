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

// AddIconInput is the folder that the icon shows, and the choice where a qbs on Windows has
// the icon.
type AddIconInput struct {
	Folder string
	Icon   IconChoice
}

// AddIconOutput is where the icon is, and why it opens a window of a browser although
// qbs has one of its own here, or nil.
type AddIconOutput struct {
	Where    string
	NoWindow error
	// Windows says that the icon which was there opened a qbs on Windows.
	Windows bool
	// Asks says that nothing was done: the input has to say which of the two qbs the icon is
	// to open.
	Asks bool
	// Kept says that the icon still opens the qbs on Windows.
	Kept bool
}

// Execute adds the icon. Where qbs has a window of its own, it installs that one first. It
// changes nothing when that window is not what the release lists, or when the icon of a qbs
// on Windows is there and the input does not say what to do with it.
func (u AddIconUseCase) Execute(in AddIconInput) (AddIconOutput, error) {
	icon, _, err := u.desktop.StartMenuIcon()
	if err != nil {
		return AddIconOutput{}, err
	}
	out := AddIconOutput{Windows: icon.OpensWindows()}
	if out.Windows && in.Icon == AskWhichQbs {
		out.Asks = true
		return out, nil
	}
	out.Kept = out.Windows && in.Icon == IconStays
	if processor, ok := u.desktop.OwnWindowRuns(); ok {
		where, err := u.addWindow(processor, in.Folder, out.Kept)
		var wrong shared.ChecksumError
		if errors.As(err, &wrong) {
			return AddIconOutput{}, fmt.Errorf("nothing was installed, and the icon is as it was: %w", err)
		}
		if err == nil {
			out.Where = where
			return out, nil
		}
		out.NoWindow = err
	}
	if out.Kept {
		return out, nil
	}
	out.Where, err = u.desktop.AddIcon("app", "--from-icon", in.Folder)
	return out, err
}

// addWindow installs qbs's own window, and points the icon at it unless that is to stay.
func (u AddIconUseCase) addWindow(processor, folder string, kept bool) (string, error) {
	program, err := overview.DownloadWindow(u.releases, u.version, processor)
	if err != nil {
		return "", err
	}
	if kept {
		err := u.desktop.ReplaceWindow(program, u.version)
		// The window is in place also without its note, as where AddWindowIcon puts it.
		if errors.As(err, new(overview.UnnotedWindow)) {
			err = nil
		}
		return "", err
	}
	return u.desktop.AddWindowIcon(program, u.version, folder)
}
