package domain

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Repository is where qbs and its releases are on GitHub.
const Repository = "apourman/qbs"

// release is the version of a qbs that came with a release, unlike one built between two.
var release = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// Released reports whether version is that of a release.
func Released(version string) bool { return release.MatchString(version) }

// Older reports whether version comes before than. Both are those of releases.
func Older(version, than string) bool { return slices.Compare(numbers(version), numbers(than)) < 0 }

func numbers(version string) (all []int) {
	for _, part := range strings.Split(version, ".") {
		n, _ := strconv.Atoi(part) // Released saw that it is one
		all = append(all, n)
	}
	return all
}

// ReleasePage is where people read about release version.
func ReleasePage(version string) string {
	return "https://github.com/" + Repository + "/releases/tag/v" + version
}
