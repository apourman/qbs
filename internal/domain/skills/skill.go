// Package skills holds the rules for a skill: a directory named for the skill
// that holds SKILL.md.
package skills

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
// line, so every synchronized skill can be invoked by the model.
func Normalize(skillMD []byte) []byte {
	text := string(skillMD)
	if !strings.HasPrefix(text, "---\n") {
		return skillMD
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return skillMD
	}
	end += 4
	lines := strings.SplitAfter(text[:end], "\n")
	filtered := lines[:0]
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSuffix(line, "\n"), "disable-model-invocation:") {
			continue
		}
		filtered = append(filtered, line)
	}
	return []byte(strings.Join(filtered, "") + text[end:])
}
