// Package domain holds the rules for a skill: a directory named for the skill
// that holds SKILL.md.
package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// Owner says who put a copy of a skill in place, which decides whether qbs
// may replace or remove it.
type Owner uint8

const (
	// User copies belong to the user; qbs preserves them unless told not to.
	User Owner = iota
	// Managed copies are the ones qbs synchronized to a harness target.
	Managed
	// Builtin catalog entries ship with qbs and are retired when a release
	// stops shipping them.
	Builtin
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ValidateName refuses a name that is not one plain directory name.
func ValidateName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid skill name %q", name)
	}
	return nil
}

// Normalize returns SKILL.md without a disable-model-invocation frontmatter
// line, so every synchronized skill can be invoked by the model. A leading byte
// order mark and CRLF line endings, which some Windows editors write, are read
// past and kept, so nothing but that line changes.
func Normalize(skillMD []byte) []byte {
	lines := strings.SplitAfter(string(skillMD), "\n")
	if !fence(strings.TrimPrefix(lines[0], "\ufeff")) {
		return skillMD
	}
	for end := 1; end < len(lines); end++ {
		if !fence(lines[end]) {
			continue
		}
		for i := 1; i < end; i++ {
			if !strings.HasPrefix(lines[i], "disable-model-invocation:") {
				continue
			}
			// The last header line leaves its line end behind: the
			// fingerprints in shipped-before-marker.txt are of that text.
			kept := ""
			if i == end-1 {
				kept = lines[i][len(strings.TrimRight(lines[i], "\r\n")):]
			}
			lines[i] = kept
		}
		return []byte(strings.Join(lines, ""))
	}
	return skillMD
}

// fence reports whether line opens or closes frontmatter.
func fence(line string) bool { return line == "---\n" || line == "---\r\n" }
