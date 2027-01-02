---
name: update-docs
description: Bring every document touched by this session's work up to date — repository docs plus the project's notes (research, specs, artifacts and backlog), including republishing changed artifacts. Use when the user says "update docs", "sync the docs", or wants documentation caught up with what was done in a session, typically before shipping or handing off.
---

# update-docs

Make the documentation match what this session actually did. Change what
the work made stale or left unrecorded, and trim what was already stale in
the docs you touch; do not rewrite docs for style. Moving content out of a README
that the README standard sends elsewhere is not a style rewrite: `update-readmes`
does it even when the text is accurate.

## 1. Inventory the session's work

List what changed and what was decided, from:

- The conversation: decisions, rejected options, facts verified, open
  questions, tickets started or finished.
- Git: commits made this session (`git log --oneline <base>..HEAD`), the
  working-tree diff, and branches merged.

## 2. Find the affected documents

`<specs>`, `<research>`, `<backlog>` and `<artifacts>` stand for the folders that
`qbs notes specs`, `qbs notes research`, `qbs notes backlog` and
`qbs notes artifacts` print, the same from every worktree.

- `<specs>/<domain>/spec.md` — the spec the work belongs to; its tickets are
  the backlog items with `area: <domain>`.
- `<specs>/roadmap.md`, when there is one — the milestone that lists the work's
  spec or item.
- `<research>/<domain>/` — notes whose findings the work confirmed, refuted,
  or extended.
- `<backlog>/items/` — items the work started, investigated, or resolved,
  and items for bugs or ideas the session found but did not act on.
- `<artifacts>/index.md` and `<artifacts>/<domain>/*.html` — pages that show
  behavior, plans, or status the work changed.
- Repository docs: `README.md`, `CONTRIBUTING.md`, `INSTALL.md`, `docs/`,
  `CONTEXT.md`, `docs/adr/`, `AGENTS.md`/`CLAUDE.md`, and skill files whose
  instructions the work changed.

Grep these for the names of changed commands, flags, files, and concepts.

## 3. Update them

- **Specs**: record decisions and scope changes; add follow-up items in the
  spec's area for deferred work.
- **Road map**: when all a milestone lists is done, say in the report that its
  `Done when:` is ready for the user to check. Only their word marks it reached.
- **Backlog**: follow `docs/agents/backlog.md` — set worked items to `doing`
  or `done` with a pointer to the commit or PR, add a dated `## Findings`
  section, and link any spec created from the item. Add new items
  for unrecorded bugs or ideas.
- **Research**: add verified findings with sources; mark superseded claims.
- **Artifacts**: follow the canonical layout rules — read the live version,
  keep the newer copy, edit the local file, bump its version in the page
  header and in `<artifacts>/index.md`, then publish that file to its existing
  URL. If this account cannot publish it, update the local file and index and
  tell the user it needs republishing from the owning account.
- **Repository docs**: fix stale usage, examples, and paths; record
  architectural decisions as ADRs when the repo keeps them. Keep each doc
  you touch lean: it describes the project as it stands today, so cut lines
  that are no longer true and move the rest out as the "What moves out"
  table in `update-readmes` says. ADRs, specs, backlog items and research
  notes are records, so they keep their dated history.
- **READMEs**: on every run that covers repository docs, run the
  `update-readmes` skill for the directories the work changed, even when no
  README looks stale. It alone owns READMEs and the README standard, so
  reading a README yourself does not replace it. Without a Skill tool, read
  its `SKILL.md` and follow it.

New work with no home gets one in the canonical layout
(`<domain>/...` in the folder of its kind); report each created path.

## 4. Report

List each document updated, created, or published (with URL and version),
and anything left stale and why. Say whether `update-readmes` ran and which
READMEs changed. Never commit the notes. Leave repository doc changes uncommitted unless the user asked
for a commit.
