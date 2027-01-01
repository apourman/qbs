package domain

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// RepositoryParts are the names by which Git takes the folder they are in for a repository,
// whatever that is called: it has a HEAD, and objects and refs or a commondir, which says where
// those two are. Objects and refs can be a file, a folder or a link, and the others no folder.
var RepositoryParts = []string{"HEAD", "objects", "refs", "commondir"}

const wholeRepository = 1 | 2 | 4

// part is what the name at i of names adds to a whole repository.
func part(names []string, i int) int {
	switch last := i == len(names)-1; {
	case names[i] == "head" && last:
		return 1
	case names[i] == "objects":
		return 2
	case names[i] == "refs":
		return 4
	case names[i] == "commondir" && last:
		return 2 | 4
	}
	return 0
}

// shortName is a name such as SRC-LO~1, which Windows also takes for a folder with a longer one.
var shortName = regexp.MustCompile(`^[^.]{1,6}~[0-9]+(\.[^.]{1,3})?$`)

// RepositoryRefusal says why work that adds or changes the paths in changed is not written to a
// folder, or "". all are the paths of every file there with the work in it, and a folder ends with
// a slash. The settings of a repository can name programs, which Git runs as soon as somebody
// looks there.
func RepositoryRefusal(all, changed []string) string {
	has := map[string]int{}  // the parts in each folder
	anywhere, unsure := 0, 0 // those in all folders, and in the ones that can be another
	for _, path := range all {
		names := folded(path)
		for i := range names {
			if part := part(names, i); part != 0 {
				has[strings.Join(names[:i], "/")] |= part
				anywhere |= part
				if another(names[:i]) {
					unsure |= part
				}
			}
		}
	}
	for _, path := range changed {
		names := folded(path)
		for i := range names {
			parts := has[strings.Join(names[:i], "/")] | unsure
			if another(names[:i]) {
				parts = anywhere
			}
			if parts == wholeRepository {
				return "qbs did not put this in your folders. It changes " + named(path) + ", in a folder that Git can take for a repository of its own, whose settings can have it run programs. Have the worker undo that, and change it yourself if you want it."
			}
		}
	}
	return ""
}

// folded is spelled also for the letters with two small forms and one capital, such as σ and ς,
// which Windows takes for the same.
func folded(path string) []string { return spelled(strings.ToUpper(path)) }

// another reports whether Windows can take the folder at names for one of another name: it has a
// short name on the way, or one that is not in UTF-8, which Git writes there in other letters.
func another(names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		return shortName.MatchString(name) || strings.ContainsRune(name, utf8.RuneError)
	})
}
