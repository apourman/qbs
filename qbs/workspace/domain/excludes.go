package domain

import (
	"slices"
	"strings"
)

// excluded is what Git ignores in a repository qbs provisions.
var excluded = []string{
	"context.md",
	".agents/skills/",
	".claude/agents/",
	".claude/skills/",
	".codex/agents/",
	".opencode/agents/",
	".opencode/skills/",
	// No trailing slash: each may be a link, which Git matches only without one.
	".artifacts",
	".backlog",
	".research",
	".specs",
	"docs/agents/",
}

// pattern escapes what a Git exclude entry would not read as itself.
var pattern = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)

// ExactExcludes returns the entries that hide the files at paths, from the
// repository's root, and no others. No path may hold a line break.
func ExactExcludes(paths []string) []string {
	var entries []string
	for _, path := range paths {
		entries = append(entries, "/"+pattern.Replace(path))
	}
	return entries
}

// AddExcludes returns a Git exclude file's content with every missing entry
// of a provisioned repository, and of more, added, and whether any was missing.
func AddExcludes(content string, more ...string) (string, bool) {
	seen := make(map[string]bool)
	for _, line := range strings.Split(content, "\n") {
		seen[strings.TrimSpace(line)] = true
	}
	var missing []string
	for _, entry := range append(slices.Clone(excluded), more...) {
		if !seen[entry] {
			missing = append(missing, entry)
		}
	}
	if len(missing) == 0 {
		return content, false
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + strings.Join(missing, "\n") + "\n", true
}

// RemoveExcludes returns a Git exclude file's content without the lines
// naming one of entries, and whether there was such a line.
func RemoveExcludes(content string, entries []string) (string, bool) {
	drop := make(map[string]bool)
	for _, entry := range entries {
		drop[entry] = true
	}
	lines := strings.SplitAfter(content, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !drop[strings.TrimSpace(line)] {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, ""), len(kept) != len(lines)
}
