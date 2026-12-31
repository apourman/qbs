package usecases

import overview "github.com/apourman/qbs/core/overview/domain"

// AddWebViewUseCase installs the WebView2 Runtime where it is missing, once the user says so.
type AddWebViewUseCase struct{ webView overview.WebView }

// NewAddWebViewUseCase returns the use case over webView.
func NewAddWebViewUseCase(webView overview.WebView) AddWebViewUseCase {
	return AddWebViewUseCase{webView}
}

// AddWebViewInput asks the user, once.
type AddWebViewInput struct{ Ask func() bool }

// Execute does nothing where the Runtime is there, or where the answer is no: the window then
// opens the page in the browser.
func (u AddWebViewUseCase) Execute(in AddWebViewInput) error {
	present, err := u.webView.Present()
	if err != nil || present || !in.Ask() {
		return err
	}
	return u.webView.Add()
}
