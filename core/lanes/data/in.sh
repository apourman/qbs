# Has the qbs of the kit find the project's notes, as it does on any computer: by a card beside
# them. The arguments are the folder of the notes and that of the code.
set -eu
[ -d "$1" ] || exit 0 # it has none
sudo chown "$(id -u):$(id -g)" "$(dirname "$1")" "$1"
printf -- '---\ncode: %s\nnotes: here\n---\n' "$2" >"$1/project.md"
