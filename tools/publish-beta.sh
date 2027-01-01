#!/bin/sh
# Publishes what the Beta workflow built from the beta branch as a pre-release, public on GitHub,
# which "qbs update" offers to nobody: tools/publish-beta.sh <file with its notes>
set -eu
notes=$1
test -s "$notes"
git fetch -q origin beta
commit=$(git rev-parse FETCH_HEAD)
run=$(gh run list --workflow beta.yml --event push --branch beta --commit "$commit" --status success --limit 1 --json databaseId -q '.[].databaseId')
[ -n "$run" ] || { echo "the Beta workflow has not built $commit" >&2; exit 1; }
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
gh run download "$run" --dir "$dir"
files=$(echo "$dir"/beta-*)
version=${files##*/beta-}
(cd "$files" && sha256sum --check --quiet --strict SHA256SUMS)
gh release create "v$version" --target "$commit" --prerelease --title "v$version" --notes-file "$notes" "$files"/*
