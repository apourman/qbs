# Writes a bundle with one commit to its output: all that ~/project is now, on the commit that
# the worker started from, which is the first argument. It writes nothing when that is the same.
set -eu
sudo chown -R "$(id -u):$(id -g)" project
cd project
rm -f .git/index.lock
git -c core.hooksPath=/dev/null add -A
made=$(git write-tree)
[ "$made" != "$(git rev-parse "$1^{tree}")" ] || exit 0
commit=$(git -c user.name=worker -c user.email=worker@localhost commit-tree "$made" -p "$1" -m work)
git -c core.hooksPath=/dev/null update-ref refs/qbs/made "$commit"
git bundle create -q - "$1..refs/qbs/made"
