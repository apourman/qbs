#!/bin/sh
# Fails when a file is out of its place in the project-structure ADR:
# - a top-level directory (tracked or new) the ADR does not record;
# - a package's build file deeper inside a reserved directory whose own
#   directory the ADR does not record;
# - a file outside a feature's layer in a package the ADR's structure block
#   declares, or at the repository root, that no `allow` line names.
# Hidden and Git-ignored paths are skipped, so a new package or a stray file
# cannot land without a recorded decision.
set -eu
cd "$(git rev-parse --show-toplevel)"

set -- docs/adr/*-project-structure.md
adr=$1
[ -f "$adr" ] || {
  echo "check-structure: no $adr; run the project-structure skill" >&2
  exit 1
}

block=$(awk '/^```structure[ \t]*$/ { on = 1; found = 1; next } on && /^```/ { exit } on { print } END { exit !found }' "$adr") || {
  echo "check-structure: no \`\`\`structure block in $adr; run the project-structure skill" >&2
  exit 1
}
bad=$(printf '%s\n' "$block" | awk 'NF == 0 || $1 ~ /^#/ { next } $1 == "package" && NF == 2 { next } $1 == "allow" && NF >= 3 { next } { print }')
[ -z "$bad" ] || {
  printf 'check-structure: bad lines in the structure block of %s; each is `package <dir>/` or `allow <pattern> <reason>`:\n%s\n' "$adr" "$bad" >&2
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

# A file passes when an allow line names it, when it sits in a recorded
# directory that is not a declared package, or when it sits in a package as
# <feature>/<layer>/... or <feature>/<layer>.<ext>.
misplaced=$(printf '%s\n' "$files" | BLOCK=$block awk '
  # glob turns an allow pattern into an anchored regex: * and ? stay within
  # one path segment, ** spans segments.
  function glob(p,   r, i, c) {
    r = "^"
    for (i = 1; i <= length(p); i++) {
      c = substr(p, i, 1)
      if (c == "*" && substr(p, i + 1, 1) == "*") {
        i++
        if (substr(p, i + 1, 1) == "/") { i++; r = r "(.*/)?" } else r = r ".*"
      } else if (c == "*") r = r "[^/]*"
      else if (c == "?") r = r "[^/]"
      else if (index(".+$(){}|", c)) r = r "[" c "]"
      else if (c == "^") r = r "\\^"
      else r = r c
    }
    return r "$"
  }
  BEGIN {
    n = split(ENVIRON["BLOCK"], line, "\n")
    for (i = 1; i <= n; i++) {
      split(line[i], f, " ")
      if (f[1] == "package") { p = f[2]; if (p !~ /\/$/) p = p "/"; pkg[p] = 1 }
      else if (f[1] == "allow") allow[++na] = glob(f[2])
    }
    layer["domain"] = layer["usecases"] = layer["data"] = layer["presentation"] = 1
  }
  $0 == "" || $0 ~ /(^|\/)\./ { next }
  {
    for (i = 1; i <= na; i++) if ($0 ~ allow[i]) next
    best = ""
    for (p in pkg) if (index($0, p) == 1 && length(p) > length(best)) best = p
    if (best == "") { if (index($0, "/") == 0) print; next }
    k = split(substr($0, length(best) + 1), part, "/")
    name = part[2]
    if (k == 2) sub(/\..*/, "", name)
    name = tolower(name)
    gsub(/[-_]/, "", name)
    if (k < 2 || !(name in layer)) print
  }')
[ -z "$misplaced" ] || {
  printf 'check-structure: files outside every feature layer; move each into <feature>/<layer>/, or add `allow <pattern> <reason>` for it to the structure block in %s:\n%s\n' "$adr" "$misplaced" >&2
  exit 1
}
