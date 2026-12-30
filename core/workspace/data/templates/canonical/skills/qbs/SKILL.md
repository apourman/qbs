---
name: qbs
description: Use QBS to initialize local AI workspace state or manage the user's global curated skill catalog. Applies to QBS initialization, a project's notes (backlog, specs, research, artifacts), and global skill synchronization.
---

# QBS

Use `qbs init` for the current repository. Run `qbs backlog` to browse and
edit the repository's backlog in a browser, and
`qbs backlog new "<title>"` to create an item with the next free number.
`qbs notes <kind>` prints the folder of a kind of the project's notes:
`backlog`, `specs`, `research` or `artifacts`.

Manage reusable skills globally with `qbs skills import`, `list`, `sync`, and
`remove`. `qbs sync` also installs the shared QBS instructions globally for
Claude, Codex, and OpenCode. Keep repository-specific context in `AGENTS.md`, `CLAUDE.md`,
the notes, in a `<domain-or-feature>/` directory of their kind's folder, and
project-local files created by the project owner. `qbs init` does not create or
modify project-local agents or skills. Track a spec's tickets as backlog items
whose `area` is the spec's directory name.
