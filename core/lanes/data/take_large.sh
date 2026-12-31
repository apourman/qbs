# Writes an archive to its output with the large files that Git LFS keeps for ~/project, of those that
# its input names, one on each line. One that is not there is left out.
set -eu
[ -d project/.git/lfs/objects ] || exit 0
cd project/.git/lfs/objects
while read -r file; do [ ! -f "$file" ] || echo "$file"; done >../asked
tar -cf - -T ../asked
rm -f ../asked
