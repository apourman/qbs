# Makes the worker's copy of the project, ~/project, what the bundle on its input holds. What
# Git ignores, such as fetched packages, stays from the worker before. That one may have
# changed anything, its Git settings too, so a copy that does not work is made anew.
set -eu
cat >start.bundle
rm -f report.json
from=$(git bundle list-heads "$PWD/start.bundle" | cut -d' ' -f2 | head -1)
fill() {
	sudo chown -R "$(id -u):$(id -g)" project &&
	rm -f project/.git/index.lock && mkdir -p project/.git/info &&
	printf 'node_modules/\n.venv/\n__pycache__/\n' >project/.git/info/exclude &&
	# Otherwise a newer Git tidies up in the background, also while the work is being saved.
	git -C project config gc.auto 0 && git -C project config maintenance.auto false &&
	git -C project -c core.hooksPath=/dev/null fetch -q --no-tags --force "$PWD/start.bundle" "+$from:refs/qbs/start" &&
	# The large files of Git LFS come after this, so it need not look for any.
	GIT_LFS_SKIP_SMUDGE=1 git -C project -c core.hooksPath=/dev/null checkout -q --force -B work refs/qbs/start &&
	git -C project clean -ffdq
}
[ -d project/.git ] && fill 2>/dev/null || {
	sudo rm -rf project
	git init -q -b work project
	fill
}
rm -f start.bundle
