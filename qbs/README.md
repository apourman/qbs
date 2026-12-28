# qbs

The QBS command-line program: a calm, local-first foundation for AI-assisted
workspaces. It is a package inside the repository's Go module (`go.mod` stays
at the repository root) and needs Go and Git to build.

```mermaid
flowchart LR
    Q[qbs] <-->|work and notes| P[Project folders and notes vault]
    Q -->|pages on this computer only| B[Browser]
    Q -->|new repository and first commit| F[Forgejo]
    Q -->|new repository and deploy key| G[GitHub]
    F -->|keeps a copy| G
```

Its features sit directly in this directory: `workspace/`, `skills/`,
`agents/`, `backlog/`, `overview/` (every project on one page, for `qbs app`),
`projects/` (making a new project), `leftovers/` and `selfupdate/`, beside
`shared/`, which holds what the two web pages have in common, and `workflows/`,
which runs several features in order to make a project. Each holds `domain/`, `usecases/`, `data/` and
`presentation/`, leaving out a layer with no code. `cmd/qbs/` is the composition
root and routes each command to its feature. New tests go in `tests/`, at the
path of the code they test. The layer rules are in
[docs/adr/0001-project-structure.md](../docs/adr/0001-project-structure.md).

## Who can use the page

`qbs app` lets in only the browser it opened, until it stops. It opens one with a ticket
that works once, signed with a key in `~/.config/qbs/app-key` that only the user can
read; a cookie does the rest. On Linux and WSL it also hangs up on programs of other
users. Addresses under `/open/` open one folder of a project's files, for artifact pages.

## Install

```sh
go install github.com/apourman/qbs/qbs/cmd/qbs@latest
```

## Build

```sh
make build   # writes bin/qbs from ./qbs/cmd/qbs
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
