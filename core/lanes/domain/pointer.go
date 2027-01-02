package domain

import (
	"slices"
	"strings"

	shared "github.com/apourman/qbs/core/shared/domain"
)

// claudeHere is the file of Claude's settings for this computer alone, which can name any folder
// as the one with the project's memories.
const claudeHere = ".claude/settings.local.json"

// Pointers returns the paths in a project's code that, as links, lead qbs to its notes.
func Pointers() []string {
	paths := []string{".claude"}
	for _, kind := range shared.NoteFolders {
		paths = append(paths, "."+kind)
	}
	return paths
}

// PointerRefusal says why work that adds or changes path is not brought in, or "". link says that
// it is a link there, and led are the paths in the code that the project's Pointers lead to
// already. Such work would have qbs take a folder that the user never saw as the project's notes.
func PointerRefusal(path string, link bool, led []string) string {
	parts := spelled(path)
	// Windows also takes a short name, such as CLAUDE~1, for .claude.
	if strings.HasPrefix(parts[0], "claude~") {
		parts[0] = ".claude"
	}
	switch name := strings.Join(parts, "/"); {
	case name == claudeHere:
		return "qbs did not bring this in. It changes " + named(path) + ", which can name any folder as the one with this project's notes. Have the worker take that out."
	case link && (slices.Contains(Pointers(), name) || slices.ContainsFunc(led, func(to string) bool {
		return strings.HasPrefix(strings.ToLower(to)+"/", name+"/")
	})):
		return "qbs did not bring this in. It makes " + named(path) + " a link, which can lead to any folder, and qbs would take that as this project's notes. Have the worker take the link out."
	}
	return ""
}

// spelled returns the names in path, in one spelling for all that a file system can take for the
// same: no case counts, and Windows leaves out dots and spaces at a name's end.
func spelled(path string) []string {
	parts := strings.Split(strings.ToLower(path), "/")
	for i, part := range parts {
		parts[i] = strings.TrimRight(part, ". ")
	}
	return parts
}
