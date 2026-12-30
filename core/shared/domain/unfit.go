package domain

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// reserved are the names that Windows keeps for devices, whatever follows a dot in them.
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])( *\..*)?$`)

// Unfit returns those of names, paths with slashes, that Windows cannot have: with a sign that it
// refuses, or in another only in its capitals.
func Unfit(names []string) []string {
	var unfit []string
	same := map[string]string{}
	for _, name := range names {
		lower := strings.ToLower(name)
		if other, there := same[lower]; there && other != name {
			unfit = append(unfit, fmt.Sprintf("%s and %s", other, name))
		}
		same[lower] = name
		for part := range strings.SplitSeq(strings.Trim(name, "/"), "/") {
			if strings.ContainsAny(part, `<>:"|?*\`) || strings.ContainsFunc(part, unicode.IsControl) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || reserved.MatchString(part) {
				unfit = append(unfit, name)
				break
			}
		}
	}
	return unfit
}

// UnfitRefusal says that names cannot be on this computer.
func UnfitRefusal(names []string) string {
	const few = 5
	more := ""
	if len(names) > few {
		more = fmt.Sprintf(" and %d more", len(names)-few)
	}
	return fmt.Sprintf("Windows cannot have these names, by a sign in them or since they differ only in capitals: %s%s. Rename them in the project first.", strings.Join(names[:min(few, len(names))], ", "), more)
}
