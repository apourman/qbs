package domain

// ProjectSkillDirectories are where a repository keeps skills of its own.
var ProjectSkillDirectories = []string{
	".agents/skills",
	".claude/skills",
	".opencode/skills",
}

// ContextDirectories hold shared, Git-ignored project knowledge. Each may be a
// link to a directory elsewhere, such as a notes vault.
var ContextDirectories = []string{".artifacts", ".backlog/items", ".research", ".specs"}

// ProvisionedPathspecs are what a provisioned repository holds locally, none
// of which Git may track.
var ProvisionedPathspecs = []string{
	".agents/skills",
	".claude/agents",
	".claude/skills",
	".codex/agents",
	".opencode/agents",
	".opencode/skills",
	".artifacts",
	".backlog",
	".research",
	".specs",
	"docs/agents",
}
