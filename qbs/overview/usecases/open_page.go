package usecases

import overview "github.com/apourman/qbs/qbs/overview/domain"

// OpenPage opens the Overview page for the user, in the browser or a window.
type OpenPage interface{ Execute(url string) }

// OpenPageUseCase opens a page in the user's browser.
type OpenPageUseCase struct{ browser overview.Browser }

// NewOpenPageUseCase returns the use case over browser.
func NewOpenPageUseCase(browser overview.Browser) OpenPageUseCase { return OpenPageUseCase{browser} }

// Execute opens url.
func (u OpenPageUseCase) Execute(url string) { u.browser.Open(url) }
