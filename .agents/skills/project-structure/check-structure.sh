#!/bin/sh
# Fails when a tracked top-level directory is not recorded in the
# project-structure ADR, so a new package cannot land without a decision.
set -eu
cd "$(git rev-parse --show-toplevel)"

adr=$(ls docs/adr/*-project-structure.md 2>/dev/null | head -n 1 || true)
if [ -z "$adr" ]; then
  echo "check-structure: no docs/adr/*-project-structure.md" >&2
  exit 1
fi

missing=$(git ls-files | grep / | cut -d/ -f1 | grep -v '^\.' | sort -u |
  while IFS= read -r dir; do
    grep -qF "\`$dir/\`" "$adr" || echo "$dir/"
  done)
if [ -n "$missing" ]; then
  echo "check-structure: top-level directories missing from $adr:" >&2
  echo "$missing" >&2
  exit 1
fi
