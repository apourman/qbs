// Package domain says what the page of qbs may open, and which pages are qbs's.
package domain

import (
	"net/url"
	"strings"
)

// Link is the address of another site, which a page asks to open.
type Link string

// Refusal says why the link is not opened; "" when it is.
func (l Link) Refusal() string {
	// A browser leaves a stray % as it is, which url.Parse refuses.
	at, err := url.Parse(strings.ReplaceAll(string(l), "%", "%25"))
	switch {
	case err == nil && at.Scheme != "https" && at.Scheme != "http":
		return "Only http and https addresses are opened."
	case err != nil || at.Hostname() == "" || strings.Contains(at.Host, "%") || strings.ContainsAny(string(l), "\" "): // a browser writes those two as %22 and %20
		return "This is not the address of a site."
	}
	return ""
}
