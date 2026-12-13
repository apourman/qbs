# qbs

The QBS command-line program: a calm, local-first foundation for AI-assisted
workspaces. It is a package inside the repository's Go module (`go.mod` stays
at the repository root) and needs Go and Git to build.

Status: only the composition root lives here so far. The features
(`workspace/`, `skills/`, `agents/`, `backlog/`, `selfupdate/`) are moving in
from `internal/`, and each will hold `domain/`, `usecases/`, `data/` and
`presentation/`. The layer rules are in
[docs/adr/0001-project-structure.md](../docs/adr/0001-project-structure.md).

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
