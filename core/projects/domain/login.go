package domain

import (
	"net"
	"net/url"
	"strings"
)

// Login is what qbs signs in to the user's Forgejo with. Token is a secret: it goes to
// Address and nowhere else.
type Login struct{ Address, Token string }

// Tidy returns l without what comes along when it is copied.
func (l Login) Tidy() Login {
	return Login{strings.TrimRight(strings.TrimSpace(l.Address), "/"), strings.TrimSpace(l.Token)}
}

// Refusal says why nobody can sign in with l, or "".
func (l Login) Refusal() string {
	if refusal := AddressRefusal(l.Address); refusal != "" {
		return refusal
	}
	if l.Token == "" || strings.ContainsFunc(l.Token, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "Copy the whole token from Forgejo, and nothing else."
	}
	return ""
}

// AddressRefusal says why no token may go to address, or "". On its way to another
// computer it could be read, unless https keeps it secret.
func AddressRefusal(address string) string {
	at, err := url.Parse(address)
	// With more in it, Git could read another address in it than Go does.
	if err != nil || at.Hostname() == "" || at.User != nil || strings.ContainsAny(address, "?#") {
		return "Write Forgejo's whole address, such as https://git.example.com."
	}
	if at.Scheme != "https" && !(at.Scheme == "http" && loopback(at.Hostname())) {
		return "Forgejo's address must start with https, unless it is on this computer."
	}
	return ""
}

// loopback reports whether host is this computer. Go would send any other spelling of localhost
// through a proxy.
func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// OnThisComputer reports whether l's Forgejo runs on this computer.
func (l Login) OnThisComputer() bool {
	at, err := url.Parse(l.Address)
	return err == nil && loopback(at.Hostname())
}
