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
go install github.com/apourman/qbs/cli/cmd/qbs@latest
```

Or from [GitHub Releases](https://github.com/apourman/qbs/releases): start `qbs-setup` on
[Windows](INSTALL.md#install-on-windows) or [Linux](INSTALL.md#install-on-linux),
elsewhere unpack an archive.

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
be a junction. `docs` may be a submodule, or a symbolic link to a folder inside
the repository, and Git ignores the guides there. `qbs init` stops before
changing anything when the link leads elsewhere, or when `docs` is a junction.

### 3. Add curated skills

Import one skill or a directory of skills:

```sh
qbs skills import /path/to/skill
qbs skills import /path/to/skill-collection
```

QBS keeps the canonical catalog at `~/.qbs/skills/` and synchronizes managed
copies to the global discovery locations for Codex, Claude, and OpenCode.
Each QBS release ships the skills tracked in its repository. `qbs sync` and
`qbs skills sync` refresh those built-in skills in the catalog, sync
them to each harness, and preserve separately imported skills. Built-in
skills a release drops leave the catalog and harnesses. `qbs sync` also
installs QBS's built-in agents, and deletes the files it generated for agents
qbs no longer ships.
Imported skills take precedence when their names match bundled
skills, except an unchanged copy of a bundled skill imported before v0.12.0,
when releases began marking the skills they install: it counts as built-in.
Syncing asks about [a skill you changed](cli/README.md#a-skill-you-changed).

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
| `qbs init` | Prepare this Git repository for local AI work. |
| `qbs app [folder]` | Open the [workshop](docs/workshop.md) with the folder's projects. Without one, the projects beside this one. |
| `qbs app --window [folder]` | The same in its own window, or a browser's. |
| `qbs app --icon [folder]` | Add its icon to a Linux desktop or the Windows Start menu, with [its own window](INSTALL.md#the-icon-on-windows). `qbs uninstall` removes an installed qbs. |
| `qbs backlog` | Browse and edit the backlog. |
| `qbs backlog new <title>` | Create a backlog item and print its path. |
| `qbs bring <folder or address>` | [Bring in a project](docs/bringing-in.md), or [all of them](docs/getting-back.md). |
| `qbs notes [kind]` | [Find](cli/README.md#where-the-notes-are) or [move](docs/moving-notes.md) the notes and [Claude's memories](docs/claude-memories.md). |
| `qbs save [name]` | Save this project's code in [Forgejo](docs/forgejo.md). |
| `qbs workers sign-in` | Sign in to Claude for [chats](docs/chat.md), [workers](docs/workers.md), with `--console` to a [Console account](docs/workers.md#with-a-console-account), or with `codex` [to Codex](docs/workers.md#codex-as-a-worker). |
| `qbs sandboxes [setup \| remove]` | Show, set up or remove the [sandboxes](docs/sandboxes.md) agents work in. |
| `qbs clean` | List worktrees, build output and temp folders old sessions left here. Deletes nothing. Not on macOS. |
| `qbs clean --apply` | Remove those that may go, never branches or uncommitted work. All ignored build output goes, even files you edited, and temp folders unchanged for 3 days, even clones. |
| `qbs usage` | Show the [tokens each project used](cli/README.md#what-qbs-usage-counts) this week. |
| `qbs sync` | Install release and cataloged skills, agents and shared instructions globally. |
| `qbs skills import <path>` | Add a skill or collection to the catalog and sync it. |
| `qbs skills list` | Show catalog and global targets. |
| `qbs skills sync` | Refresh and re-sync every cataloged skill. |
| `qbs skills remove <name>` | Remove a cataloged skill and its managed copies. |
| `qbs update` | Update QBS and [what it installed](cli/README.md#what-qbs-update-does). |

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

When the project's [notes are in the notes folder](cli/README.md#where-the-notes-are),
the four note folders are made there instead.

Shared agent instructions are global. `qbs sync` writes `~/.claude/rules/qbs.md`
and a marked block in `~/.codex/AGENTS.md` (or `$CODEX_HOME/AGENTS.md`) and
`~/.config/opencode/AGENTS.md`. Edits to that file or block are replaced without
asking: keep yours in another rules file, or outside the block. A repository's
own `AGENTS.md` and `CLAUDE.md` stay its owners'; `qbs init` removes only
unedited copies from older QBS versions, with their Git excludes.

## Configuration

These environment variables help when a machine has non-standard locations:

| Variable | Purpose |
| --- | --- |
| `QBS_HOME` | Move `~/.qbs/`: the catalog, sandboxes and [Forgejo](docs/forgejo.md). |
| `QBS_SKILL_TARGETS` | Provide an OS-specific path list of global skill targets. |
| `QBS_UPDATE_BRANCH` | Tell the local update hook which branch to watch (default: the branch `origin/HEAD` names, else `master`). |

The Setup page of `qbs app` shows what new projects use, such as your notes folder,
Forgejo and GitHub. [What each one needs](app/README.md#what-a-new-project-uses).

## Modules

| Module | What it is for |
| --- | --- |
| [`core/`](core/README.md) | The rules, use cases and stored data. |
| [`cli/`](cli/README.md) | The commands and the `qbs` program. |
| [`app/`](app/README.md) | The page of `qbs app` and its Windows window. |

## Build from source

QBS is a small Go program that needs only Git at run time.

```sh
git clone https://github.com/apourman/qbs.git
cd qbs
make test
make build
bin/qbs --version
```

`make test` runs the layout and README checks, the Go tests, and the skills' script tests, which need Python with
numpy and OpenImageIO, or [uv](https://docs.astral.sh/uv/) to fetch them. The layout is recorded in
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

[MIT](LICENSE), with [third-party
notices](THIRD_PARTY_NOTICES.md).

## Design principles

- **Local first.** Workspace records are authoritative on disk.
- **Global skills, local context.** Reusable skills travel with the user;
  project-specific context stays with the project.
- **Explicit ownership.** QBS marks managed copies and protects unmanaged
  files.
- **Boring operations.** Initialization is safe to repeat, and synchronization
  is deterministic.
- **Small surface area.** A few commands should cover the common path.
