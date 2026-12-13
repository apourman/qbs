# qbs

The QBS command-line program: a calm, local-first foundation for AI-assisted
workspaces. It is a package inside the repository's Go module (`go.mod` stays
at the repository root) and needs Go and Git to build.

Status: every feature lives here: `workspace/` (`usecases/`, `data/`,
`presentation/`), `skills/` and `backlog/` (all four layers), `agents/`
(`domain/`, `usecases/`, `data/`) and `selfupdate/` (`usecases/`, `data/`,
`presentation/`). A feature leaves out a layer with no code. The legacy CLI
dispatch in `internal/` still routes commands to them until it moves into
`cmd/qbs/`. The layer rules are in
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
