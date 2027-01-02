#!/bin/sh
# Usage: leftovers.sh, from the primary checkout. Removes nothing.
# Runs the preview of qbs clean, which can pass a thousand lines, and prints
# only the worktrees it keeps, with the reason for each, then its total. When
# qbs clean fails, it prints only the error and exits 1.
if ! out=$(qbs clean 2>&1); then
  printf '%s\n' "$out" | head -n 1
  exit 1
fi
# A worktree's line holds "  <path> (<reason>)"; its build output has longer
# paths. The folders in .claude/worktrees include the ones Git no longer lists.
worktrees=$(git worktree list --porcelain | sed -n 's/^worktree //p')
primary=$(printf '%s\n' "$worktrees" | head -n 1)
folders=$({ printf '%s\n' "$worktrees"; find "$primary/.claude/worktrees" -mindepth 1 -maxdepth 1 2>/dev/null; } | sed 's/.*/  & (/')
# qbs writes paths the Windows way there, and Git and find do not.
case $(uname -s) in MINGW* | MSYS*) folders=$(printf '%s\n' "$folders" | tr / '\\') ;; esac
printf '%s\n' "$out" | grep '^keep' | grep -F "$folders"
printf '%s\n' "$out" | tail -n 1
