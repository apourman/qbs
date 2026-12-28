package domain

import (
	"path"
	"path/filepath"
	"strings"
)

// ProjectSkillDirectories are where a repository keeps skills of its own.
var ProjectSkillDirectories = []string{
	".agents/skills",
	".claude/skills",
	".opencode/skills",
}

// ContextDirectories hold shared, Git-ignored project knowledge. Each may be a
// link or a Windows junction to a directory elsewhere, such as a notes vault.
var ContextDirectories = []string{".artifacts", ".backlog/items", ".research", ".specs"}

// Guides are the files qbs init may write in docs/agents.
var Guides = []string{"backlog.md", "domain.md", "issue-tracker.md", "triage.md"}

// GuidesIn returns where the guides are when docs is the folder at that path.
// Both are from the repository's root, with slashes.
func GuidesIn(docs string) []string {
	var guides []string
	for _, name := range Guides {
		guides = append(guides, path.Join(docs, "agents", name))
	}
	return guides
}

// ProvisionedPathspecs are what a provisioned repository holds locally, none
// of which Git may track: every exclude but context.md, which a repository
// may track.
var ProvisionedPathspecs = func() []string {
	var paths []string
	for _, entry := range excluded {
		if entry != "context.md" {
			paths = append(paths, strings.TrimSuffix(entry, "/"))
		}
	}
	return paths
}()

// Within says whether path is root or under it. Both are real paths, with no
// link left to follow.
func Within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}
