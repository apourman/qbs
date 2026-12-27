package domain

import (
	"net"
	"net/url"
	"strings"
)

// Profile is what the page says about a project besides its work and notes.
type Profile struct {
	// About is the first paragraph of its README, or "".
	About string
	// Remotes are the addresses its Git repository is copied to. They may hold
	// a password, so they are never shown.
	Remotes []string
	// Git says whether Remotes are known: the project is a Git repository.
	Git bool
}

// CopyHost returns the host of a remote that is not this computer, such as
// github.com, or "" when there is none.
//
// ponytail: a remote counts as a copy, though it may be behind. Compare its
// branches if that ever misleads.
func (p Profile) CopyHost() string {
	for _, remote := range p.Remotes {
		host := remoteHost(remote)
		ip := net.ParseIP(host)
		if host != "" && !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
			return host
		}
	}
	return ""
}

// OnlyHere reports whether losing this computer would lose the project's code.
func (p Profile) OnlyHere() bool { return p.Git && p.CopyHost() == "" }

// remoteHost returns the host in a Git remote's address, or "" for a path.
func remoteHost(remote string) string {
	if strings.Contains(remote, "://") {
		address, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		return address.Hostname()
	}
	// What is left is user@host:path or a path, which may start with a drive.
	host, _, ok := strings.Cut(remote, ":")
	if !ok || len(host) == 1 || strings.ContainsAny(host, `/\`) {
		return ""
	}
	return host[strings.LastIndex(host, "@")+1:]
}
