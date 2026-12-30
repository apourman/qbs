#!/bin/sh
# Fails when a tracked README breaks the update-readmes standard:
# - a section over SECTION_WORDS words, or a README over TOTAL_WORDS;
# - a section naming more than TOUR_FILES distinct source files (a file tour);
# - a link into the project's notes, beside the code or outside the repository, or
#   a cited backlog item number (plain mentions pass: a backlog tool's README names them);
# - a table cell that is only a file or directory name, unlinked, though the
#   path exists;
# - a relative link to a missing file, or a #anchor with no matching heading.
# Mermaid blocks do not count as words. Budgets can be set in the environment.
set -eu
cd "$(git rev-parse --show-toplevel)"
SECTION_WORDS=${SECTION_WORDS:-350}
TOTAL_WORDS=${TOTAL_WORDS:-1200}
TOUR_FILES=${TOUR_FILES:-5}
export SECTION_WORDS TOTAL_WORDS TOUR_FILES

fail=0
for readme in $(git -c core.quotePath=false ls-files -co --exclude-standard | grep -E '(^|/)README\.md$'); do
  [ -f "$readme" ] || continue
  awk -v F="$readme" '
    function slug(h) {
      h = tolower(h); gsub(/`/, "", h); gsub(/[^a-z0-9 _-]/, "", h); gsub(/ /, "-", h); return h
    }
    function has_anchor(file, a,   line, h) {
      if (!(file in loaded)) {
        loaded[file] = 1
        while ((getline line < file) > 0) {
          sub(/^\357\273\277/, "", line) # a byte order mark
          if (line ~ /^```/) fence = !fence
          if (!fence && line ~ /^#+ /) { h = line; sub(/^#+ +/, "", h); anchors[file SUBSEP slug(h)] = 1 }
        }
        close(file); fence = 0
      }
      return ((file SUBSEP a) in anchors)
    }
    function close_section() {
      if (title != "" || words > 0) {
        if (words > ENVIRON["SECTION_WORDS"]) bad(title " has " words " words (limit " ENVIRON["SECTION_WORDS"] "): move the detail to a child README or docs/")
        n = 0; for (k in tour) n++
        if (n > ENVIRON["TOUR_FILES"]) bad(title " names " n " source files (limit " ENVIRON["TOUR_FILES"] "): a file tour belongs in doc comments")
      }
      delete tour; words = 0
    }
    function bad(msg) { printf "%s: %s\n", F, msg; failed = 1 }
    function test(p, flag) { if (p !~ /^[A-Za-z0-9_.\/-]+$/) return 1; return system("test -" flag " \"" p "\"") }
    BEGIN { dir = F; if (!sub(/\/[^\/]*$/, "", dir)) dir = "."; title = "(opening)" }
    { sub(/\r$/, "") } # a CRLF blank line is not a word
    NR == 1 { sub(/^\357\273\277/, "") } # a byte order mark
    /^```/ {
      if (!fence) { fence = 1; mermaid = ($0 ~ /^```mermaid/) } else { fence = 0; mermaid = 0 }
      next
    }
    fence { if (!mermaid) words += NF; next }
    /^#+ / {
      lvl = match($0, /[^#]/) - 1
      if (lvl <= 2) { close_section(); title = "section \"" $0 "\"" }
    }
    {
      words += NF; total += NF
      if ($0 ~ /\]\([^)]*\.(backlog|research|specs|artifacts)\//) bad("line " NR " links into the notes of the project, which are Git-ignored")
      if (tolower($0) ~ /(backlog (item )?|ticket |issue )#?[0-9]+/ ) bad("line " NR " cites a backlog item or ticket number")
      line = $0
      while (match(line, /`[A-Za-z0-9_.\/-]+\.(go|ts|tsx|js|jsx|py|rs|sh|java|kt|cs|rb|swift|c|cpp|h)`/)) {
        tour[substr(line, RSTART, RLENGTH)] = 1; line = substr(line, RSTART + RLENGTH)
      }
      if ($0 ~ /^\|/) {
        m = split($0, cells, "|")
        for (i = 2; i < m; i++) {
          c = cells[i]; gsub(/^ +| +$/, "", c)
          if (c ~ /^`[A-Za-z0-9_.\/-]+\/?`$/) {
            p = substr(c, 2, length(c) - 2); path = (dir == "." ? "" : dir "/") p
            if (test(path, "e") == 0) bad("line " NR " table cell " c " is not linked")
          }
        }
      }
      line = $0
      while (match(line, /\]\([^)]+\)/)) {
        t = substr(line, RSTART + 2, RLENGTH - 3); line = substr(line, RSTART + RLENGTH)
        sub(/ .*/, "", t)
        if (t ~ /^[a-z][a-z0-9+.-]*:/ || t == "") continue
        a = ""; i = index(t, "#")
        if (i) { a = substr(t, i + 1); t = substr(t, 1, i - 1) }
        path = (t == "" ? F : (dir == "." ? "" : dir "/") t)
        depth = 0; parts = split(path, part, "/")
        for (k = 1; k <= parts && depth >= 0; k++) depth += part[k] == ".." ? -1 : part[k] != "" && part[k] != "."
        if (depth < 0) { bad("line " NR " links out of the repository, to " t); continue }
        if (t != "" && test(path, "e") != 0) { bad("line " NR " links to missing " t); continue }
        if (a != "" && path ~ /\.md$/ && test(path, "f") == 0 && !has_anchor(path, a)) bad("line " NR " links to missing anchor #" a " in " path)
      }
    }
    END {
      close_section()
      if (total > ENVIRON["TOTAL_WORDS"]) bad("has " total " words (limit " ENVIRON["TOTAL_WORDS"] "): move sections to child READMEs or docs/")
      exit failed
    }' "$readme" || fail=1
done
exit $fail
