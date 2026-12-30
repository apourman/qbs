package domain

import (
	"slices"
	"strings"
)

// Unsent is what a branch on this computer has that no branch of origin has.
type Unsent struct {
	Count int
	// Marked says that one of them holds the mark that was asked for.
	Marked bool
}

// Folders are the code folders of the user's projects.
type Folders interface {
	Folders() ([]string, error)
}

// Reports remembers why the last try to save a project's code failed.
type Reports interface {
	// Report keeps why for the project in dir, and forgets it when why is "".
	Report(dir, why string)
	Why(dir string) string
}

// Bundled is the Forgejo that comes with qbs.
type Bundled interface {
	// Address returns where it answers, or "" until it was set up.
	Address() string
	// Possible reports whether this computer can run it.
	Possible() bool
}

// Watched returns those of branches whose new work goes to the server: the staging branch
// and the main one, which byDefault names where it is called something else. A branch of the
// user's own is theirs to send.
func Watched(branches []string, byDefault string) []string {
	var watched []string
	for _, name := range []string{"next", "main", "master", byDefault} {
		if slices.Contains(branches, name) && !slices.Contains(watched, name) {
			watched = append(watched, name)
		}
	}
	return watched
}

// Behind says in what to do why the server refused code, from what Git or the server said.
func Behind(said string) string {
	for _, sign := range []string{"non-fast-forward", "fetch first", "stale info", "[rejected]"} {
		if strings.Contains(said, sign) {
			return "Forgejo has changes that this computer does not have. Run git pull in the project's folder, then press Save now."
		}
	}
	return said
}
