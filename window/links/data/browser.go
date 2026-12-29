//go:build windows

// Package data reaches the user's browser.
package data

import (
	"golang.org/x/sys/windows"

	"github.com/apourman/qbs/window/links/domain"
)

// Browser is the one Windows opens web addresses with.
type Browser struct{}

var _ domain.Browser = Browser{}

func (Browser) Open(link domain.Link) error {
	address, err := windows.UTF16PtrFromString(string(link))
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), address, nil, nil, windows.SW_SHOWNORMAL)
}
