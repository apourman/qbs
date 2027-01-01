#!/bin/sh
# Prints the version that HEAD gets as a beta: the release its changes since the last one lead to,
# counted as release-please counts before 1.0, and a number that no beta of it has yet.
set -eu
cd "$(git rev-parse --show-toplevel)"
last=$(tr -d '[:space:]' < VERSION)
minor=${last#*.}
changes=$(git log --no-merges --format=%B "v$last..HEAD")
if printf '%s\n' "$changes" | grep -qE '^(feat|feature)(\([^)]*\))?: |^[a-z]+(\([^)]*\))?!: |^BREAKING[ -]CHANGE: '; then
  next=${last%%.*}.$((${minor%.*} + 1)).0
else
  next=${last%.*}.$((${last##*.} + 1))
fi
beta=$(git tag --list "v$next-beta.*" | sed 's/.*-beta\.//' | sort -n | tail -n 1)
printf '%s-beta.%s\n' "$next" "$((${beta:-0} + 1))"
