# Makes all that OpenCode keeps in a sandbox anew, as codex.sh does for Codex: $1 is the folder that is
# kept for the project's workers, $2 the kit, $3 the model, $4 the copy of the project, and $5 the
# conversation to carry on, or empty. It says "forgotten" when that is not there.
set -eu
config=$HOME/.config/opencode
# keep saves the conversation $2 from OpenCode's database to the folder $1, unless what is there is longer.
keep() {
	opencode export "$2" >"$1/$2.new" 2>/dev/null || : >"$1/$2.new"
	if [ "$(wc -c <"$1/$2.new")" -gt "$(cat "$1/$2.json" 2>/dev/null | wc -c)" ]; then mv "$1/$2.new" "$1/$2.json"; else rm -f "$1/$2.new"; fi
}
mkdir -p "$1"
if [ "${3-}" = "" ]; then # it is only to save one
	keep "$1" "$5"
	exit 0
fi
[ -z "$5" ] || keep "$1" "$5" # it may be further here, when qbs was ended in the middle of it
rm -rf "$config" "$HOME/.local/share/opencode" "$HOME/.local/state/opencode" "$HOME/.cache/opencode" "$HOME/.agents/skills"
[ ! -d "$HOME/.opencode" ] || find "$HOME/.opencode" -mindepth 1 -maxdepth 1 ! -name bin -exec rm -rf {} +
mkdir -p "$config" "$HOME/.agents"
# The project's own settings for OpenCode do not count, since they could name other models or share the
# conversation. So its instructions are named here.
own=
for name in AGENTS.md CLAUDE.md; do
	[ -n "$own" ] || [ ! -f "$4/$name" ] || own="\"$4/$name\""
done
# Everything it asks goes to that model of that provider, also what it asks beside the work.
printf '{"enabled_providers": ["opencode"], "model": "opencode/%s", "small_model": "opencode/%s", "share": "disabled", "autoupdate": false, "instructions": [%s]}\n' "$3" "$3" "$own" >"$config/opencode.json"
ln -s "$2/.opencode/AGENTS.md" "$config/AGENTS.md"
ln -s "$2/.claude/skills" "$HOME/.agents/skills"
[ -n "$5" ] || exit 0
if [ ! -f "$1/$5.json" ]; then
	echo forgotten
	exit 0
fi
# It belongs to the folder in which that is done, and answers nobody elsewhere.
cd "$4"
opencode import "$1/$5.json" >/dev/null
