package domain

import "strings"

// Place is a folder that qbs only reads: one of this computer, or one of a Linux in WSL.
type Place struct {
	// WSL says that Folder is in a Linux of this Windows, the one called Distro or, for "",
	// the usual one.
	WSL    bool
	Distro string
	// Folder is a whole path, as its own system writes it.
	Folder string
}

// InWSL returns the folder that path, as Windows writes it, leads to in WSL, and whether it does.
func InWSL(path string) (Place, bool) {
	slashed := strings.ReplaceAll(path, `\`, "/")
	for _, host := range []string{"//wsl.localhost/", "//wsl$/"} {
		if len(slashed) > len(host) && strings.EqualFold(slashed[:len(host)], host) {
			distro, folder, _ := strings.Cut(slashed[len(host):], "/")
			return Place{WSL: true, Distro: distro, Folder: "/" + strings.Trim(folder, "/")}, distro != ""
		}
	}
	return Place{}, false
}

// String writes p as Windows and people do.
func (p Place) String() string {
	switch {
	case !p.WSL:
		return p.Folder
	case p.Distro == "":
		return p.Folder + " in WSL"
	}
	return `\\wsl.localhost\` + p.Distro + strings.ReplaceAll(p.Folder, "/", `\`)
}
