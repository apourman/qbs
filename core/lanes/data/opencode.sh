# Makes all that OpenCode keeps in a sandbox anew, as codex.sh does for Codex: $1 is the folder that is
# kept for the project's workers, $2 the kit, $3 the model and $4 the conversation to carry on, or
# empty, and $5 the copy of the project. It says "forgotten" when that conversation is not there.
set -eu
config=$HOME/.config/opencode
rm -rf "$config" "$HOME/.local/share/opencode" "$HOME/.local/state/opencode" "$HOME/.cache/opencode" "$HOME/.agents/skills"
mkdir -p "$config" "$HOME/.agents" "$1"
# Everything it asks goes to that model of that provider, also what it asks beside the work.
printf '{"enabled_providers": ["opencode"], "model": "opencode/%s", "small_model": "opencode/%s", "share": "disabled", "autoupdate": false}\n' "$3" "$3" >"$config/opencode.json"
ln -s "$2/.opencode/AGENTS.md" "$config/AGENTS.md"
ln -s "$2/.claude/skills" "$HOME/.agents/skills"
[ -n "$4" ] || exit 0
if [ ! -f "$1/$4.json" ]; then
	echo forgotten
	exit 0
fi
# It belongs to the folder in which that is done, and answers nobody elsewhere.
cd "$5"
opencode import "$1/$4.json" >/dev/null
