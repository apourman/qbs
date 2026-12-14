#!/bin/sh
# Fails when a top-level directory (tracked or new; ignored and hidden ones
# are skipped) is not recorded in the project-structure ADR, or when a
# package's build file sits deeper inside a reserved directory whose own
# directory the ADR does not record, so a new package cannot land without a
# decision.
set -eu
cd "$(git rev-parse --show-toplevel)"

set -- docs/adr/*-project-structure.md
adr=$1
[ -f "$adr" ] || {
  echo "check-structure: no $adr; run the project-structure skill" >&2
  exit 1
}

unrecorded() {
  while IFS= read -r dir; do
    grep -qF "\`$dir\`" "$adr" || echo "$dir"
  done
}

files=$(git ls-files -co --exclude-standard)

missing=$(printf '%s\n' "$files" | cut -s -d/ -f1 | grep -v '^\.' | sort -u | sed 's|$|/|' | unrecorded)
[ -z "$missing" ] || {
  printf 'check-structure: top-level directories missing from %s:\n%s\n' "$adr" "$missing" >&2
  exit 1
}

# ponytail: a fixed list of build file names; add a toolchain's when one is missed.
nested=$(printf '%s\n' "$files" |
  grep -E '^(contracts|docs|infra|tools)/(.+/)?(package\.json|go\.mod|Cargo\.toml|pyproject\.toml|setup\.py|pom\.xml|build\.gradle(\.kts)?|[^/]+\.(cs|fs)proj|[^/]+\.gemspec|composer\.json|mix\.exs|pubspec\.yaml|Package\.swift|galaxy\.yml|Chart\.yaml)$' |
  sed 's|/[^/]*$|/|' | sort -u | unrecorded)
[ -z "$nested" ] || {
  printf 'check-structure: packages inside reserved directories; move each to the root, or record its directory in %s as a deviation:\n%s\n' "$adr" "$nested" >&2
  exit 1
}
