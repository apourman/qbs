package usecases

import overview "github.com/apourman/qbs/qbs/overview/domain"

// OpenWindowUseCase opens a page in a window of its own.
type OpenWindowUseCase struct {
	desktop overview.Desktop
	browser overview.Browser
}

// NewOpenWindowUseCase returns the use case over desktop and browser.
func NewOpenWindowUseCase(desktop overview.Desktop, browser overview.Browser) OpenWindowUseCase {
	return OpenWindowUseCase{desktop, browser}
}

// Execute opens url, in the ordinary browser when nothing here makes such windows.
func (u OpenWindowUseCase) Execute(url string) {
	if !u.desktop.Window(url) {
		u.browser.Open(url)
	}
}
