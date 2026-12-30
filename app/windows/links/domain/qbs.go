package domain

import "net/url"

// Qbs is the qbs that the window shows, by the address the window opened last.
type Qbs struct{ Address string }

// Has reports whether address is in this qbs: contracts/app-address.md says that its
// pages share the scheme, host and port.
func (q Qbs) Has(address string) bool {
	own, err := url.Parse(q.Address)
	if err != nil || own.Host == "" {
		return false
	}
	at, err := url.Parse(address)
	return err == nil && at.Scheme == own.Scheme && at.Host == own.Host
}

// Keeps reports whether the window may go to address: within this qbs, or to what the
// window opened itself, such as a page of its own that says what is wrong.
func (q Qbs) Keeps(address string) bool {
	return q.Has(address) || address != "" && address == q.Address
}
