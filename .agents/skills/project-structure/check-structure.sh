#!/bin/sh
# Fails when a top-level directory (tracked or new; ignored and hidden ones
# are skipped) is not recorded in the project-structure ADR, so a new package
# cannot land without a decision.
set -eu
cd "$(git rev-parse --show-toplevel)"

set -- docs/adr/*-project-structure.md
adr=$1
[ -f "$adr" ] || {
  echo "check-structure: no $adr; run the project-structure skill" >&2
  exit 1
}

missing=$(git ls-files -co --exclude-standard | cut -s -d/ -f1 | grep -v '^\.' | sort -u |
  while IFS= read -r dir; do
    grep -qF "\`$dir/\`" "$adr" || echo "$dir/"
  done)
[ -z "$missing" ] || {
  printf 'check-structure: top-level directories missing from %s:\n%s\n' "$adr" "$missing" >&2
  exit 1
}
