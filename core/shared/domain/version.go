package domain

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Repository is where qbs and its releases are on GitHub.
const Repository = "apourman/qbs"

// release is the version of a qbs that came with a release, unlike one built between two. A beta,
// such as 0.77.0-beta.1, is one that came out to be tried before 0.77.0.
var release = regexp.MustCompile(`^\d+\.\d+\.\d+(-beta\.\d+)?$`)

// Released reports whether version is that of a release.
func Released(version string) bool { return release.MatchString(version) }

// Beta reports whether version, that of a release, is one of a beta.
func Beta(version string) bool { return strings.Contains(version, "-beta.") }

// Older reports whether version comes before than. Both are those of releases, and a beta comes
// before the release it is for.
func Older(version, than string) bool {
	version, beta, isBeta := strings.Cut(version, "-beta.")
	than, thanBeta, thanIsBeta := strings.Cut(than, "-beta.")
	if order := slices.Compare(numbers(version), numbers(than)); order != 0 {
		return order < 0
	}
	if isBeta != thanIsBeta {
		return isBeta
	}
	return slices.Compare(numbers(beta), numbers(thanBeta)) < 0
}

func numbers(version string) (all []int) {
	for _, part := range strings.Split(version, ".") {
		n, _ := strconv.Atoi(part) // Released saw that it is one
		all = append(all, n)
	}
	return all
}
