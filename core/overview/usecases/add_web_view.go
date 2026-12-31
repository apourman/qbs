package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// AddWebViewUseCase installs the WebView2 Runtime where it is missing, once the user says so.
type AddWebViewUseCase struct{ webView overview.WebView }

// NewAddWebViewUseCase returns the use case over webView.
func NewAddWebViewUseCase(webView overview.WebView) AddWebViewUseCase {
	return AddWebViewUseCase{webView}
}

// AddWebViewInput is the user's answer, which is no until they were asked.
type AddWebViewInput struct{ Yes bool }

// Execute does nothing where the Runtime is there. Where it is missing and the input does not
// say yes, it reports that it asks: without it the window opens the page in the browser.
func (u AddWebViewUseCase) Execute(in AddWebViewInput) (asks bool, err error) {
	present, err := u.webView.Present()
	switch {
	case err != nil || present:
		return false, err
	case !in.Yes:
		return true, nil
	}
	return false, u.webView.Add()
}
