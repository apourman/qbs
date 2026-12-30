package domain

import (
	"net"
	"net/url"
	"slices"
	"strings"
)

// Profile is what the page says about a project besides its work and notes.
type Profile struct {
	// About is the first paragraph of its README, or "".
	About string
	// NotesDir is the directory its note folders are really in, which is not
	// the project's own when they are links.
	NotesDir string
	// Remotes are the addresses its Git repository is copied to. They may hold
	// a password, so only Places are shown.
	Remotes []string
	// Git says whether Remotes are known: the project is a Git repository.
	Git bool
	// Forge is the web address of the user's Forgejo, or "".
	Forge string
}

// Place is a repository holding a project's code.
type Place struct {
	// Host says where it is, such as GitHub, Forgejo or a host's name.
	Host string
	// Name is its owner and name there, such as me/x.
	Name string
	// URL opens it in a browser. It is "" when nothing says how.
	URL string
}

// Places returns where Remotes lead, without any user or password in them.
func (p Profile) Places() []Place {
	var places []Place
	forge, err := url.Parse(p.Forge)
	if err != nil || forge.Scheme != "http" && forge.Scheme != "https" {
		forge = nil
	}
	for _, remote := range p.Remotes {
		web, host, path := splitRemote(remote)
		place := Place{Host: host, Name: strings.TrimSuffix(strings.Trim(path, "/"), ".git")}
		switch {
		case local(host):
			place.Host = "This computer"
			if forge != nil && host != "" {
				place.Host, place.URL = "Forgejo", forge.JoinPath(place.Name).String()
			}
		case forge != nil && strings.EqualFold(host, forge.Hostname()):
			place.Host, place.URL = "Forgejo", forge.JoinPath(place.Name).String()
		case strings.EqualFold(host, "github.com"):
			place.Host, web = "GitHub", "https"
			fallthrough
		case web != "":
			place.URL = (&url.URL{Scheme: web, Host: strings.ToLower(host), Path: "/" + place.Name}).String()
		}
		if !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	return places
}

// CopyHost returns the host of a remote that is not this computer, such as
// github.com, or "" when there is none.
//
// ponytail: a remote counts as a copy, though it may be behind. Compare its
// branches if that ever misleads.
func (p Profile) CopyHost() string {
	for _, remote := range p.Remotes {
		if _, host, _ := splitRemote(remote); !local(host) {
			return host
		}
	}
	return ""
}

// OnlyHere reports whether losing this computer would lose the project's code.
func (p Profile) OnlyHere() bool { return p.Git && p.CopyHost() == "" }

// local reports whether host is this computer.
func local(host string) bool {
	ip := net.ParseIP(host)
	return host == "" || strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()
}

// splitRemote returns the host and path in a Git remote's address, and as web
// the scheme of one that a browser can open too. A path has no host.
func splitRemote(remote string) (web, host, path string) {
	if strings.Contains(remote, "://") {
		address, err := url.Parse(remote)
		if err != nil {
			return "", "", ""
		}
		if address.Scheme == "http" || address.Scheme == "https" {
			web = address.Scheme
		}
		return web, address.Hostname(), address.Path
	}
	// What is left is user@host:path or a path, which may start with a drive.
	host, path, ok := strings.Cut(remote, ":")
	if !ok || len(host) == 1 || strings.ContainsAny(host, `/\`) {
		return "", "", remote
	}
	return "", host[strings.LastIndex(host, "@")+1:], path
}
