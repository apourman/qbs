#!/bin/sh
# Fails when a file is out of its place in the project-structure ADR:
# - a top-level directory (tracked or new) the ADR does not record;
# - a build file outside every package the ADR's structure block declares,
#   so a new package cannot land as a plain directory;
# - a file outside a feature's layer in a declared package, or at the
#   repository root, that no `allow` line names.
# It warns, without failing, when a file in a feature's domain/, usecases/ or
# data/ names another feature's layer, when a presentation/ file names another
# feature's data/ or presentation/, or when shared/ names a feature. It reads
# code, not prose or data files, and the `integration` directory the block
# names is exempt.
# Hidden and Git-ignored paths are skipped, and inherited packages keep their
# own layout.
set -eu
cd "$(git rev-parse --show-toplevel)"

set -- docs/adr/*-project-structure.md
adr=$1
[ -f "$adr" ] || {
  echo "check-structure: no $adr; run the project-structure skill" >&2
  exit 1
}

block=$(tr -d '\r' <"$adr" | awk 'NR == 1 { sub(/^\357\273\277/, "") } /^```structure[ \t]*$/ { on = 1; found = 1; next } on && /^```/ { exit } on { print } END { exit !found }') || {
  echo "check-structure: no \`\`\`structure block in $adr; run the project-structure skill" >&2
  exit 1
}

files=$(git -c core.quotePath=false ls-files -co --exclude-standard)

missing=$(printf '%s\n' "$files" | cut -s -d/ -f1 | grep -v '^\.' | sort -u | sed 's|$|/|' |
  while IFS= read -r dir; do grep -qF "\`$dir\`" "$adr" || echo "$dir"; done)
[ -z "$missing" ] || {
  printf 'check-structure: top-level directories missing from %s:\n%s\n' "$adr" "$missing" >&2
  exit 1
}

# A file passes when an allow line names it, when it sits in an inherited
# package, or when it sits in a declared package's feature root as
# <feature>/<layer>/..., since every layer is a directory. Outside every
# package, a build file fails and a file at the root fails; others sit in a
# recorded directory and pass.
printf '%s\n' "$files" | BLOCK=$block ADR=$adr awk '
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
  function dir(p) { return p ~ /\/$/ ? p : p "/" }
  BEGIN {
    # root[d] is package d'\''s feature root, or "" when d is inherited.
    n = split(ENVIRON["BLOCK"], line, "\n")
    for (i = 1; i <= n; i++) {
      k = split(line[i], f, " ")
      if (k == 0 || f[1] ~ /^#/) continue
      if (f[1] == "package" && k >= 2 && k <= 3) root[dir(f[2])] = dir(k == 3 ? f[3] : f[2])
      else if (f[1] == "inherited" && k >= 3) root[dir(f[2])] = ""
      else if (f[1] == "allow" && k >= 3) allow[++na] = glob(f[2])
      else if (f[1] == "integration" && k >= 3) integration[dir(f[2])] = 1
      else bad = bad line[i] "\n"
    }
    if (bad != "") {
      printf "check-structure: bad lines in the structure block of %s; each is `package <dir>/ [<feature-root>/]`, `inherited <dir>/ <reason>`, `integration <dir>/ <reason>` or `allow <pattern> <reason>`:\n%s", ENVIRON["ADR"], bad
      exit 1
    }
    layer["domain"] = layer["usecases"] = layer["data"] = layer["presentation"] = 1
    # ponytail: a fixed list of build file names; add a toolchain'\''s when one is missed.
    build = "(^|/)(package[.]json|go[.]mod|Cargo[.]toml|pyproject[.]toml|setup[.]py|pom[.]xml|build[.]gradle([.]kts)?|[^/]+[.](cs|fs)proj|[^/]+[.]gemspec|composer[.]json|mix[.]exs|pubspec[.]yaml|Package[.]swift|galaxy[.]yml|Chart[.]yaml|project[.]godot)$"
  }
  $0 == "" || $0 ~ /(^|\/)\./ { next }
  {
    for (i = 1; i <= na; i++) if ($0 ~ allow[i]) next
    pkg = ""
    for (d in root) if (index($0, d) == 1 && length(d) > length(pkg)) pkg = d
    if (pkg == "") {
      if ($0 ~ build) unbuilt = unbuilt $0 "\n"
      else if (index($0, "/") == 0) misplaced = misplaced $0 "\n"
      next
    }
    if (root[pkg] == "") next
    if (index($0, root[pkg]) != 1) { misplaced = misplaced $0 "\n"; next }
    k = split(substr($0, length(root[pkg]) + 1), part, "/")
    name = key(part[2])
    if (k < 3 || !(name in layer)) { misplaced = misplaced $0 "\n"; next }
    # Remember the file for the cross-feature scan, and its package'\''s feature.
    feature[root[pkg], key(part[1])] = 1
    # ponytail: prose, data and images name paths without importing them; skip them by extension.
    if (!(root[pkg] part[1] "/" in integration) && tolower($0) !~ /[.](md|markdown|txt|rst|adoc|html?|css|svg|png|jpe?g|gif|webp|ico|json|ya?ml|toml|lock|csv|sql)$/) {
      nl++; layered[nl] = $0; froot[nl] = root[pkg]; ffeature[nl] = key(part[1]); flayer[nl] = name
    }
  }
  # key spells a feature or layer name the way every language can: lowercase,
  # without - or _ (order-history, order_history, OrderHistory).
  function key(s) { s = tolower(s); gsub(/[-_]/, "", s); return s }
  # crossings lists the other features file i names, with the layer named.
  function crossings(i,   line, ref, n, seg, to, tl, out, seen) {
    while ((getline line < layered[i]) > 0) {
      line = key(line)
      # A feature, then its layer after a path separator, a brace (Rust) or
      # an import (Python), as in crate::billing::{domain or billing import usecases.
      while (match(line, /[a-z0-9]+([\/.:\\]+[{ ]*|[ ]import[ ])(domain|usecases|data|presentation)([^a-z0-9]|$)/)) {
        ref = substr(line, RSTART, RLENGTH)
        line = substr(line, RSTART + RLENGTH)
        n = split(ref, seg, /[^a-z0-9]+/)
        to = seg[1]; tl = seg[n] == "" ? seg[n - 1] : seg[n]
        if (to == ffeature[i] || !((froot[i], to) in feature) || seen[to "/" tl]++) continue
        if (ffeature[i] == "shared") { if (to != "shared") out = out " " to "/" tl }
        else if (to == "shared") continue
        else if (flayer[i] != "presentation" || tl == "data" || tl == "presentation") out = out " " to "/" tl
      }
    }
    close(layered[i])
    return out
  }
  END {
    if (bad != "") exit 1
    for (i = 1; i <= nl; i++) if ((c = crossings(i)) != "") crossed = crossed layered[i] " ->" c "\n"
    if (crossed != "") printf "check-structure: warning: files that reach another feature; only presentation/ may, and only its usecases/ and domain/, and shared/ uses no feature. Move the sequence to the integration layer the structure block names, or record each as an exception (project-structure Adopt step 4), in %s:\n%s", ENVIRON["ADR"], crossed
    if (unbuilt != "") printf "check-structure: build files outside every declared package; declare the directory with `package <dir>/` or `inherited <dir>/ <reason>`, or add `allow <pattern> <reason>`, in the structure block of %s:\n%s", ENVIRON["ADR"], unbuilt
    if (misplaced != "") printf "check-structure: files outside every feature layer; move each into <feature>/<layer>/, or add `allow <pattern> <reason>` for it to the structure block in %s:\n%s", ENVIRON["ADR"], misplaced
    if (unbuilt != "" || misplaced != "") exit 1
  }' >&2
