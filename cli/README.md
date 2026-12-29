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
