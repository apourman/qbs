package domain

import (
	"regexp"
	"strings"
)

var (
	sessionID       = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	notAlphanumeric = regexp.MustCompile(`[^a-zA-Z0-9]`)
)

// IsSession reports whether name is a session's, as Claude Code names the temp
// folder of each one, or what is left of it when its removal stopped half-way.
func IsSession(name string) bool { return sessionID.MatchString(strings.TrimSuffix(name, Removing)) }

// HoldsSessions reports whether the temp folder called name holds the sessions
// started in the repository at primary or in its .claude/worktrees. Claude Code
// names it for the directory they started in, with a dash for every character
// but letters and digits.
//
// Every other name that starts the same is left out, since a session started
// in repo/web and one in the repository repo-web get the same name.
//
// ponytail: repositories at a/b and a-b share one name too, and nothing in the
// folder tells them apart; read the sessions' transcripts if that ever matters.
func HoldsSessions(primary, name string) bool {
	own := notAlphanumeric.ReplaceAllString(primary, "-")
	return name == own || strings.HasPrefix(name, own+"--claude-worktrees-")
}
