<div align="center">

# QBS

### A calm, local-first foundation for AI-assisted workspaces

QBS prepares a repository for AI work and keeps one curated skill catalog in
sync across the tools you use.

<p>
  <a href="https://github.com/apourman/qbs/releases"><img src="https://img.shields.io/github/v/release/apourman/qbs?display_name=tag&sort=semver" alt="Latest release"></a>
  <a href="https://github.com/apourman/qbs/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/apourman/qbs/release.yml?label=release" alt="Release workflow status"></a>
</p>

<img src="docs/qbs-terminal.svg" alt="An animated terminal showing QBS preparing a workspace" width="720">

</div>

## Why QBS?

AI tools are most useful when they share the same vocabulary, instructions,
research notes, and reusable workflows. QBS gives those pieces a predictable
home without taking ownership of your project files or sending local triage
work to a hosted service.

| Need | QBS provides |
| --- | --- |
| Start a repository | `qbs init` creates local AI workspace structure and guidance. |
| Reuse skills and agents | `qbs sync` installs curated skills and generated agents globally for Codex, Claude, and OpenCode. |
| Keep context local | Research, specifications, triage records, and domain context stay in the workspace. |
| Stay predictable | Existing files are preserved, generated copies are marked, and hosted projection is opt-in. |

## Quick start

### 1. Install QBS

With Go installed:

```sh
go install github.com/apourman/qbs/qbs/cmd/qbs@latest
```

Or download a release archive from [GitHub Releases](https://github.com/apourman/qbs/releases).

Check the installation:

```sh
qbs --version
```

### 2. Prepare a repository

From the repository you want to work in:

```sh
qbs init
```

QBS creates the local structure for research, specifications, and engineering
guidance. It also configures shared Git excludes so private workspace context
does not get committed accidentally. A workspace folder that is a link to a
directory elsewhere, such as a notes vault, is used as it is; on Windows it may
be a junction. `docs` may be a symbolic link to a folder inside the repository,
and Git then ignores the guides where the link leads. When `docs` is, or leads
into, a submodule or another repository inside this one, the guides are excluded
there too, if that repository's Git directory is inside this one. `qbs init`
stops before changing anything when the link leads elsewhere, or when `docs` is a
junction.

### 3. Add curated skills

Import one skill or a directory of skills:

```sh
qbs skills import /path/to/skill
qbs skills import /path/to/skill-collection
```

QBS keeps the canonical catalog at `~/.qbs/skills/` and synchronizes managed
copies to the global discovery locations for Codex, Claude, and OpenCode.
Each QBS release ships the skills tracked in its repository. `qbs sync` and
`qbs skills sync` refresh those built-in skills in the canonical catalog, sync
them to each harness, and preserve separately imported skills. Built-in
skills a newer release drops are removed from the catalog and their managed
copies. `qbs sync` also
installs QBS's built-in agents, and deletes the files it generated for agents
qbs no longer ships.
Separately imported skills take precedence when their names match bundled
skills, except an unchanged copy of a bundled skill imported before v0.12.0,
when releases began marking the skills they install: it counts as built-in.

## The skill lifecycle

```mermaid
flowchart LR
    A[Skill source] -->|qbs skills import| B[Canonical catalog<br/>~/.qbs/skills]
    R[Skills shipped in this QBS release] -->|qbs sync or qbs skills sync| B
    B -->|qbs skills sync| C[Codex]
    B -->|qbs skills sync| D[Claude]
    B -->|qbs skills sync| E[OpenCode]
    F[Conversation] --> C
    F --> D
    F --> E
```

Managed copies are normalized for conversation-first use: QBS removes the
`disable-model-invocation` frontmatter setting while importing or syncing a
skill. The original source directory is not changed.

## Everyday commands

| Command | What it does |
| --- | --- |
| `qbs init` | Prepare the current Git repository for local AI work. |
| `qbs app [folder]` | Open Home: what waits for you in every project in the folder, with each one's work, notes and repositories, and New project and Setup screens. Without a folder, the projects beside the current one. |
| `qbs app --window [folder]` | The same in a window of its own, through Chrome, Edge or Chromium. |
| `qbs app --icon [folder]` | Add its icon to a Linux desktop's menu or, from WSL, the Windows Start menu. |
| `qbs backlog` | Browse and edit `.backlog/items/` at the address it prints. |
| `qbs backlog new <title>` | Create a backlog item with the next free number and print its path. |
| `qbs clean` | List what old sessions left of this repository: worktrees, build output and Claude Code's temp folders under `/tmp`, with sizes and why each stays or goes. Deletes nothing. Linux and WSL only. |
| `qbs clean --apply` | Remove those that may go. Branches and uncommitted work stay. Everything in ignored build output goes, even files you edited, and everything in temp folders unchanged for 3 days, even clones. |
| `qbs usage` | Show the [tokens each project used](qbs/README.md#what-qbs-usage-counts) this week. |
| `qbs sync` | Refresh skills shipped with this release, sync cataloged skills, and install generated agents and shared instructions globally. |
| `qbs skills import <path>` | Add a skill or collection to the catalog and sync it. |
| `qbs skills list` | Show the catalog and configured global targets. |
| `qbs skills sync` | Refresh release skills and re-sync every cataloged skill. |
| `qbs skills remove <name>` | Remove a cataloged skill and its managed copies. |
| `qbs update` | Update an installed QBS release on supported platforms. |

Add `--force` to `qbs skills import` to replace an existing catalog entry. QBS
never silently replaces a skill it does not manage.

## What `qbs init` creates

Initialization is deliberately small:

```text
your-repository/
├── docs/agents/       # local engineering guidance
├── .artifacts/        # local HTML pages
├── .backlog/items/    # local backlog: bugs, ideas, and spec tickets
├── .research/         # local research notes
└── .specs/            # local specifications
```

Shared agent instructions are global, not per repository. `qbs sync` writes
them to `~/.claude/rules/qbs.md` for Claude and to a marked QBS block in
`~/.codex/AGENTS.md` (or `$CODEX_HOME/AGENTS.md`) and
`~/.config/opencode/AGENTS.md`, leaving the rest of those files untouched. A
repository's own `AGENTS.md` and `CLAUDE.md` are left to its owners; `qbs init`
removes only unedited copies that older QBS versions generated, along with
their Git excludes.

Curated skills remain global. QBS does not create or modify project-local
harness skill directories during initialization.

## Configuration

QBS works out of the box, but these environment variables are useful when a
machine has non-standard locations:

| Variable | Purpose |
| --- | --- |
| `QBS_HOME` | Move the canonical catalog from `~/.qbs/`. |
| `QBS_SKILL_TARGETS` | Provide an OS-specific path list of global skill targets. |
| `QBS_UPDATE_BRANCH` | Tell the local update hook which branch to watch (default: the branch `origin/HEAD` names, else `master`). |

The Setup page of `qbs app` shows what new projects use, such as your notes folder,
Forgejo and GitHub. [What each one needs](qbs/README.md#what-a-new-project-uses).

## Modules

| Module | What it is for |
| --- | --- |
| [`qbs/`](qbs/README.md) | The `qbs` command-line program. |

## Build from source

QBS is a small Go program with no runtime dependencies beyond Git for project
commands.

```sh
git clone https://github.com/apourman/qbs.git
cd qbs
make test
make build
bin/qbs --version
```

`make test` runs the layout check in `tools/check-structure.sh`, the README check in `tools/check-readmes.sh`, the Go tests,
the reddit-research and backlog-dispatch script tests, and the 3d-asset-pipeline camera and crop checks, which need Python with numpy and
OpenImageIO, or [uv](https://docs.astral.sh/uv/) to fetch them. The repository layout is recorded in
[docs/adr/0001-project-structure.md](docs/adr/0001-project-structure.md).

For local release artifacts and an end-to-end smoke test:

```sh
make release-artifacts
make smoke-release
```

See [INSTALL.md](INSTALL.md) for release installation, local installation,
updates, and platform details. See [CONTRIBUTING.md](CONTRIBUTING.md) for
commit and release conventions.

## License

[MIT](LICENSE). Some bundled skills keep
[their authors' own notice](THIRD_PARTY_NOTICES.md).

## Design principles

- **Local first.** Workspace records are authoritative on disk.
- **Global skills, local context.** Reusable skills travel with the user;
  project-specific context stays with the project.
- **Explicit ownership.** QBS marks managed copies and protects unmanaged
  files.
- **Boring operations.** Initialization is safe to repeat, and synchronization
  is deterministic.
- **Small surface area.** A few commands should cover the common path.
