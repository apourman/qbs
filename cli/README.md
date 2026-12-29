# The qbs command

The commands of `qbs`, and the program itself: `cmd/qbs/` builds it, wires it together and
routes each command to its feature. A command reads its arguments, calls the
[core](../core/README.md) and prints. For `qbs app` and `qbs backlog` it also picks the port
and prints the address, and the [page](../app/README.md) answers there. It needs Go and Git to
build.

```mermaid
flowchart LR
    T[Terminal] --> C[cli]
    C -->|use cases| K[core]
    C -->|what it listens on| A[app]
```

It is one of three packages of a Go module whose `go.mod` is at the repository root. The layer
rules are in [docs/adr/0001-project-structure.md](../docs/adr/0001-project-structure.md).

## Install

```sh
go install github.com/apourman/qbs/cli/cmd/qbs@latest
```

## A skill you changed

It is yours. qbs keeps a fingerprint in each copy it installs, so it can tell a changed
copy from an old one. `qbs sync` and `qbs skills sync` ask before they replace a changed one,
in a tool's folder or in the catalog:

- **No**, or nobody there to answer, keeps your copy and counts it as skipped. A built-in
  skill you changed in the catalog is then what the tools get.
- **Yes** replaces it.

`qbs skills remove`, or a release that no longer ships the skill, leaves the copies you changed
in the tools' folders. Such a release also leaves the one you changed in the catalog, while
`qbs skills remove` deletes it there. `qbs skills import --force` replaces every copy of the
skills it imports, changed or not, without asking.

A copy installed before qbs kept fingerprints counts as changed when it differs from the
catalog's. In the catalog itself it counts as unchanged.

## What `qbs update` does

1. It installs the latest release over itself, or the one you name, once that matches the
   release's checksum and starts. If either fails, everything stays as it was. When you have the
   latest already, it is not downloaded again.
2. The new qbs then updates the skills, the agents and the shared instructions, with a line for
   each. What you never installed stays out. [A skill you changed](#a-skill-you-changed) is kept
   and named; `qbs sync` asks before it replaces it.

When a part fails, its line says why, the others are updated all the same, and the command fails.
Run `qbs update` again to finish.

It does not update the Windows window. When that is older, it names `qbs app --icon <folder>`: give
that the folder your icon opens, since it sets the icon too. After `qbs update <version>` to a
version from before this, it names the commands for all other parts.

With `sudo`, it replaces only qbs, since the rest is in your home folder and not in root's. Run
`qbs update` again without it, or `qbs sync` when you named a version. The app says when a part is
[older than qbs](../app/README.md#the-version), and
[contracts/finish-update.md](../contracts/finish-update.md) how the old qbs starts the new one.

## What `qbs usage` counts

It shows the tokens Claude Code and Codex used in the last 7 days, or `--days N`, by
project, agent and model, the most first. A worktree counts towards its project. It
reads the logs both keep on this computer, below `~/.claude/projects/` and
`~/.codex/sessions/`, or below `CLAUDE_CONFIG_DIR` and `CODEX_HOME`, and takes only
folders, models and token counts out of them.

Chats, sessions run on the Windows side and Codex sessions you archived are not
counted. Claude Code deletes old logs by itself, so a long period may show less than
was used.

## Build

```sh
make build   # writes bin/qbs from ./cli/cmd/qbs
```

## Tests

```sh
make test
```

Tests that play a person in the browser need `chrome-headless-shell`, and the one
that makes a project on a real Forgejo needs `podman` and Forgejo's image. Each is
skipped where those are missing. To get the image:

```sh
podman pull data.forgejo.org/forgejo/forgejo:17-rootless
```

`tests/cmd/qbs/` holds those that build the real program and run it, with its page.
