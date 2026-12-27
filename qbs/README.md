# qbs

The QBS command-line program: a calm, local-first foundation for AI-assisted
workspaces. It is a package inside the repository's Go module (`go.mod` stays
at the repository root) and needs Go and Git to build.

Its features sit directly in this directory: `workspace/`, `skills/`,
`agents/`, `backlog/`, `overview/` (every project on one page, for `qbs app`),
`projects/` (making a new project), `leftovers/` and `selfupdate/`, beside
`shared/`, which holds what the two web pages have in common, and `workflows/`,
which runs several features in order to make a project. Each holds `domain/`, `usecases/`, `data/` and
`presentation/`, leaving out a layer with no code. `cmd/qbs/` is the composition
root and routes each command to its feature. New tests go in `tests/`, at the
path of the code they test. The layer rules are in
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
