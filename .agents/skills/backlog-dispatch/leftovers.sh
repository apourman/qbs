#!/bin/sh
# Usage: leftovers.sh, from the primary checkout. Removes nothing.
# Runs the preview of qbs clean, which can pass a thousand lines, and prints
# only the worktrees it keeps, with the reason for each, then its total. When
# qbs clean fails, it prints only the error and exits 1.
if ! out=$(qbs clean 2>&1); then
  printf '%s\n' "$out" | head -n 1
  exit 1
fi
# A worktree's line holds "  <path> (<reason>)"; its build output has longer paths.
worktrees=$(git worktree list --porcelain | sed -n 's/^worktree \(.*\)/  \1 (/p')
printf '%s\n' "$out" | grep '^keep' | grep -F "$worktrees
(Git no longer lists it"
printf '%s\n' "$out" | tail -n 1
