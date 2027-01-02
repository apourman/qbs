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

// Reports remembers what the saving of a project's code does now, and why the last try failed.
type Reports interface {
	// Report keeps why for the project in dir, and forgets it when why is "".
	Report(dir, why string)
	Why(dir string) string
	// SetDoing keeps what is done now for the project in dir, in words for the user, or "" once it is.
	SetDoing(dir, doing string)
	Doing(dir string) string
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

// Complete reports whether copied has every name of from, at the same commit.
func Complete(copied, from map[string]string) bool {
	for name, commit := range from {
		if copied[name] != commit {
			return false
		}
	}
	return true
}

// Covers reports whether here has every name that there has.
func Covers(here, there map[string]string) bool {
	for name := range there {
		if _, ok := here[name]; !ok {
			return false
		}
	}
	return true
}

// Mine reports whether what is there under names came from this project: there is one, and
// has says so for each.
func Mine(names []string, there map[string]string, has func(name, head string) (bool, error)) (bool, error) {
	mine := false
	for _, name := range names {
		head, shared := there[name]
		if !shared {
			continue
		}
		if ok, err := has(name, head); err != nil || !ok {
			return false, err
		}
		mine = true
	}
	return mine, nil
}

// Shown returns the one of copies that a project's page speaks of: the first that failed, or
// else the first. copies holds at least one.
func Shown(copies []Copy) Copy {
	for _, one := range copies {
		if one.Problem != "" {
			return one
		}
	}
	return copies[0]
}
