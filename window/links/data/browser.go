// Package data reaches the user's browser.
package data

import (
	"os/exec"

	"github.com/apourman/qbs/window/links/domain"
)

// Browser is the one Windows opens web addresses with.
type Browser struct{}

var _ domain.Browser = Browser{}

func (Browser) Open(link domain.Link) error {
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", string(link))
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
