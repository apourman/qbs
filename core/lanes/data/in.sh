# Has the qbs of the kit find the project's notes, as it does on any computer: by a card beside
# them. Then it makes the folder for what that qbs asks, without what an earlier worker left there,
# before anybody can ask. The arguments are the folder of the notes, that of the code, and that one.
set -eu
rm -rf "$3"
mkdir -p "$3"
[ -d "$1" ] || exit 0 # it has none
sudo chown "$(id -u):$(id -g)" "$(dirname "$1")" "$1"
printf -- '---\ncode: %s\nnotes: here\n---\n' "$2" >"$1/project.md"
