// Package usecases holds what the user does with links.
package usecases

import "github.com/apourman/qbs/app/windows/links/domain"

// OpenLinkInput is a link, and the page that asks for it while the window shows Qbs.
type OpenLinkInput struct {
	Qbs  domain.Qbs
	Page string
	Link domain.Link
}

// OpenLinkUseCase: a user follows a link from qbs to another site.
type OpenLinkUseCase struct{ browser domain.Browser }

func NewOpenLinkUseCase(browser domain.Browser) *OpenLinkUseCase {
	return &OpenLinkUseCase{browser: browser}
}

// Execute opens the link in the user's browser when a page of qbs asks for it. It returns
// what to tell the user when it does not; "" when it does.
func (u *OpenLinkUseCase) Execute(in OpenLinkInput) string {
	if !in.Qbs.Has(in.Page) {
		return "Only the page of qbs opens links."
	}
	if reason := in.Link.Refusal(); reason != "" {
		return reason
	}
	if err := u.browser.Open(in.Link); err != nil {
		return "Windows could not open this link: " + err.Error()
	}
	return ""
}
