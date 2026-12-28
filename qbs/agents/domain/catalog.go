// Package domain holds the rules for qbs's built-in agents: the
// harness-neutral catalog and how each agent renders for a harness.
package domain

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// schemaVersion is the catalog version this build reads.
const schemaVersion = 1

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Catalog is the harness-neutral source model for QBS agents.
type Catalog struct {
	Version int                     `yaml:"version"`
	Models  map[string]ModelProfile `yaml:"models"`
	Agents  []Agent                 `yaml:"agents"`
	// Retired names the agents qbs shipped before and no longer does, so
	// sync can delete the files it generated for them.
	Retired []string `yaml:"retired,omitempty"`
}

// ModelProfile maps a neutral model profile to each harness's native model ID.
type ModelProfile struct {
	Codex    string `yaml:"codex"`
	OpenCode string `yaml:"opencode"`
	Claude   string `yaml:"claude"`
}

// Agent describes behavior and capabilities independently of a harness format.
type Agent struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Model       string   `yaml:"model"`
	Reasoning   string   `yaml:"reasoning"`
	Permission  string   `yaml:"permission"`
	Tools       []string `yaml:"tools"`
	Skills      []string `yaml:"skills,omitempty"`
	Isolation   string   `yaml:"isolation"`
	Prompt      string   `yaml:"prompt"`
}

// Validate enforces the portable schema before any harness files are written.
func (c Catalog) Validate() error {
	if c.Version != schemaVersion {
		return fmt.Errorf("validate agent definitions: version must be %d", schemaVersion)
	}
	if len(c.Models) == 0 {
		return errors.New("validate agent definitions: at least one model profile is required")
	}
	profileNames := make([]string, 0, len(c.Models))
	for name := range c.Models {
		profileNames = append(profileNames, name)
	}
	sort.Strings(profileNames)
	for _, name := range profileNames {
		profile := c.Models[name]
		if !namePattern.MatchString(name) {
			return fmt.Errorf("validate agent definitions: invalid model profile name %q", name)
		}
		if strings.TrimSpace(profile.Codex) == "" || strings.TrimSpace(profile.OpenCode) == "" || strings.TrimSpace(profile.Claude) == "" {
			return fmt.Errorf("validate agent definitions: model profile %q requires codex, opencode, and claude values", name)
		}
	}
	if len(c.Agents) == 0 {
		return errors.New("validate agent definitions: at least one agent is required")
	}
	seen := make(map[string]bool, len(c.Agents))
	for i, agent := range c.Agents {
		label := fmt.Sprintf("agent %d", i+1)
		if agent.Name != "" {
			label = fmt.Sprintf("agent %q", agent.Name)
		}
		if !namePattern.MatchString(agent.Name) {
			return fmt.Errorf("validate agent definitions: %s has an invalid name", label)
		}
		if seen[agent.Name] {
			return fmt.Errorf("validate agent definitions: duplicate agent name %q", agent.Name)
		}
		seen[agent.Name] = true
		if strings.TrimSpace(agent.Description) == "" || strings.TrimSpace(agent.Prompt) == "" {
			return fmt.Errorf("validate agent definitions: %s requires description and prompt", label)
		}
		if _, ok := c.Models[agent.Model]; !ok {
			return fmt.Errorf("validate agent definitions: %s references unknown model profile %q", label, agent.Model)
		}
		if !oneOf(agent.Reasoning, "low", "medium", "high", "xhigh", "max") {
			return fmt.Errorf("validate agent definitions: %s has invalid reasoning %q", label, agent.Reasoning)
		}
		if !oneOf(agent.Permission, "read-only", "workspace-write") {
			return fmt.Errorf("validate agent definitions: %s has invalid permission %q", label, agent.Permission)
		}
		if !oneOf(agent.Isolation, "shared", "worktree") {
			return fmt.Errorf("validate agent definitions: %s has invalid isolation %q", label, agent.Isolation)
		}
		if agent.Isolation == "worktree" && agent.Permission != "workspace-write" {
			return fmt.Errorf("validate agent definitions: %s cannot use worktree isolation without workspace-write permission", label)
		}
		if len(agent.Tools) == 0 {
			return fmt.Errorf("validate agent definitions: %s requires at least one tool capability", label)
		}
		toolSeen := make(map[string]bool, len(agent.Tools))
		for _, tool := range agent.Tools {
			if !oneOf(tool, "read", "search", "shell", "web", "skills", "write") {
				return fmt.Errorf("validate agent definitions: %s has unknown tool capability %q", label, tool)
			}
			if toolSeen[tool] {
				return fmt.Errorf("validate agent definitions: %s repeats tool capability %q", label, tool)
			}
			toolSeen[tool] = true
		}
		if agent.Permission == "read-only" && toolSeen["write"] {
			return fmt.Errorf("validate agent definitions: %s grants write tools with read-only permission", label)
		}
		skillSeen := make(map[string]bool, len(agent.Skills))
		for _, skill := range agent.Skills {
			if !namePattern.MatchString(skill) {
				return fmt.Errorf("validate agent definitions: %s has invalid skill name %q", label, skill)
			}
			if skillSeen[skill] {
				return fmt.Errorf("validate agent definitions: %s repeats skill %q", label, skill)
			}
			skillSeen[skill] = true
		}
	}
	for _, name := range c.Retired {
		// The name becomes a file name to delete, so it must be a plain one.
		if !namePattern.MatchString(name) || seen[name] {
			return fmt.Errorf("validate agent definitions: invalid retired agent name %q", name)
		}
	}
	return nil
}

func oneOf(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
