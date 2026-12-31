# Makes the home that Codex has in a sandbox, $1, anew: what an earlier worker left there, such as
# settings, must not steer the next one. Its databases are in it too, which break when two machines
# share them. Three things come from elsewhere: the sign-in from $2, the conversations from $3, and
# the user's instructions, helper agents and skills from the kit, $4. $3 or $4 is empty where only the
# sign-in matters.
set -eu
rm -rf "$1"
mkdir -p "$1"
ln -s "$2/auth.json" "$1/auth.json"
[ -n "$3" ] || exit 0
mkdir -p "$3/sessions" "$HOME/.agents"
ln -s "$3/sessions" "$1/sessions"
ln -s "$4/.codex/AGENTS.md" "$1/AGENTS.md"
ln -s "$4/.codex/agents" "$1/agents"
rm -rf "$HOME/.agents/skills"
ln -s "$4/.claude/skills" "$HOME/.agents/skills"
