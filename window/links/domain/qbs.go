package domain

import "net/url"

// Qbs is the qbs that the window shows, by the address that opened it.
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
