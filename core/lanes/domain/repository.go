package domain

import (
	"regexp"
	"slices"
	"strings"
)

// repositoryParts are the names by which Git takes the folder they are in for a repository,
// whatever that is called: it has a HEAD, and objects and refs or a commondir, which says where
// those two are. Each can be a file, a folder or a link.
var repositoryParts = map[string]int{"head": 1, "objects": 2, "refs": 4, "commondir": 2 | 4}

const wholeRepository = 1 | 2 | 4

// shortName is a name such as SRC-LO~1, which Windows also takes for a folder with a longer one.
var shortName = regexp.MustCompile(`^[^.]{1,6}~[0-9]+(\.[^.]{1,3})?$`)

// RepositoryRefusal says why work that adds or changes the paths in changed is not written to a
// folder, or "". all are the paths of every file in the project with the work in it. The settings
// of a repository can name programs, which Git runs as soon as somebody looks there.
func RepositoryRefusal(all, changed []string) string {
	has := map[string]int{} // the parts in each folder
	anywhere, short := 0, 0 // those in all folders, and in the ones with a short name on the way
	for _, path := range all {
		names := folded(path)
		for i, name := range names {
			part := repositoryParts[name]
			if part == 0 {
				continue
			}
			has[strings.Join(names[:i], "/")] |= part
			anywhere |= part
			if shortened(names[:i]) {
				short |= part
			}
		}
	}
	for _, path := range changed {
		names := folded(path)
		for i := range names {
			parts := has[strings.Join(names[:i], "/")] | short
			if shortened(names[:i]) { // it can be any of them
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

func shortened(folders []string) bool { return slices.ContainsFunc(folders, shortName.MatchString) }
