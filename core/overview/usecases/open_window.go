package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// OpenWindowUseCase opens a page in a window of its own.
type OpenWindowUseCase struct {
	desktop overview.Desktop
	browser overview.Browser
}

// NewOpenWindowUseCase returns the use case over desktop and browser.
func NewOpenWindowUseCase(desktop overview.Desktop, browser overview.Browser) OpenWindowUseCase {
	return OpenWindowUseCase{desktop, browser}
}

// OpenWindowInput is the address of the page, and the folder it is for when qbs's own
// window may show it, or "".
type OpenWindowInput struct{ URL, Folder string }

// Execute opens the page in qbs's own window when that is wanted and installed, else in
// one of a browser, and in the ordinary browser when nothing here makes such windows.
func (u OpenWindowUseCase) Execute(in OpenWindowInput) {
	if in.Folder != "" && u.desktop.OwnWindow(in.Folder) {
		return
	}
	if !u.desktop.Window(in.URL) {
		u.browser.Open(in.URL)
	}
}
