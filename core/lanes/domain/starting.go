package domain

import (
	"path"
	"slices"
	"strconv"
	"strings"
)

// startingFiles are the files of a project by which a program of the user's starts another one by
// itself, without anybody building or testing: the settings and hooks of agents, what an editor runs
// when it opens a folder, and hooks of Git. One that ends in a slash is a folder, with all in it,
// and * is any one name. Instructions, skills and commands of agents are words, and are not here.
var startingFiles = []string{
	// Claude. A folder of skills can be a plugin, which has hooks and servers of its own.
	".claude/settings.json", ".claude/settings.local.json", ".claude/hooks/", ".mcp.json",
	".claude/skills/*/.claude-plugin/", ".claude/skills/*/hooks/", ".claude/skills/*/.mcp.json", ".claude/skills/*/.lsp.json",
	// Codex, Cursor and OpenCode.
	".codex/config.toml", ".codex/hooks.json", ".codex/hooks/",
	".cursor/hooks.json", ".cursor/hooks/", ".cursor/mcp.json", ".cursor/worktrees.json",
	"opencode.json", "opencode.jsonc", "tui.json", "tui.jsonc", ".opencode/package.json",
	".opencode/plugin/", ".opencode/plugins/", ".opencode/tool/", ".opencode/tools/",
	// Editors, and the agent of VS Code.
	".vscode/tasks.json", ".vscode/settings.json", ".vscode/mcp.json", ".idea/startup.xml", ".idea/workspace.xml",
	".github/hooks/", ".github/copilot/settings.json", ".github/copilot/settings.local.json",
	// Git.
	".husky/", ".githooks/",
}

// HooksIn marks those of changes that are in the folder, given from the project's top, that the
// project's Git takes its hooks from.
func HooksIn(changes []Change, folder string) {
	under := folded(folder)
	for i, c := range changes {
		names := folded(c.Path)
		changes[i].Hook = len(names) >= len(under) && slices.Equal(names[:len(under)], under)
	}
}

// StartsPrograms reports whether c is a file by which programs start by themselves, also in a
// folder further down, where somebody can open an editor or an agent too.
func (c Change) StartsPrograms() bool {
	names := folded(c.Path)
	return c.Hook || slices.ContainsFunc(startingFiles, func(file string) bool {
		want := strings.Split(strings.TrimSuffix(file, "/"), "/")
		for i := range names {
			rest := names[i:]
			n := min(len(rest), len(want))
			// A path that ends on the way there is a file or a link in the place of that folder.
			if (len(rest) <= len(want) || strings.HasSuffix(file, "/")) && slices.EqualFunc(rest[:n], want[:n], namedAs) {
				return true
			}
		}
		return false
	})
}

// namedAs reports whether name is want, or the short name that Windows also takes for it, such as
// SETTIN~1.JSO for settings.json.
func namedAs(name, want string) bool {
	if name == want || want == "*" {
		return true
	}
	bare := strings.TrimLeft(want, ".")
	ending := path.Ext(bare)
	stem := strings.ReplaceAll(strings.TrimSuffix(bare, ending), ".", "")
	ending = ending[:min(len(ending), 4)]
	number, ok := strings.CutPrefix(name, stem[:min(len(stem), 6)]+"~")
	if !ok || !strings.HasSuffix(number, ending) {
		return false
	}
	_, err := strconv.Atoi(strings.TrimSuffix(number, ending))
	return err == nil
}
