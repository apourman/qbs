# Gives ~/project the large files that Git LFS keeps for it, from the archive on its input. They take
# the place of those that an earlier worker left, which that one may have changed. Then each file is
# itself wherever the copy has its pointer. Of one that is not there the pointer stays.
set -eu
command -v git-lfs >/dev/null || {
	echo "it is older than this qbs and has no Git LFS. Clear it on the project's page, then the next worker gets a new one" >&2
	exit 1
}
rm -rf project/.git/lfs
mkdir -p project/.git/lfs/objects
tar -xf - -C project/.git/lfs/objects
cd project
git -c core.hooksPath=/dev/null lfs checkout
