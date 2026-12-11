# Project structure

qbs adopts the QBS project structure (the `project-structure` skill) where
its code already is, guards against new drift, and moves the rest through
backlog items with `area: project-structure`.

## Map

The repository is one owned package: the Go module
`github.com/apourman/qbs`, which builds the `qbs` command.

| Directory | Kind or role |
| --- | --- |
| `cmd/` | Composition root: `cmd/qbs/main.go` |
| `internal/` | The package's code, to be layered as `domain/`, `app/`, `adapters/in/`, `adapters/out/` |
| `docs/` | Reserved: repo-wide docs and these ADRs |
| `tools/` | Reserved: `tools/check-structure.sh` |
| `scripts/` | Serves as `tools/`: release and local-update scripts, to merge into `tools/` |
| `.agents/` | The skill catalog, embedded into the binary by `builtin_skills.go` |
| `.github/` | CI workflows |
| `.specs/` | Feature specs |

## Deviations

- **The package is the repository root**, not a top-level directory. It is
  the only package, and moving it would change the
  `go install github.com/apourman/qbs/cmd/qbs@latest` path. The root Go
  package stays because `go:embed` reaches only its own directory and below,
  so the catalog in `.agents/skills` is embedded from there.
- **The layer guard is a Go test**, `structure_test.go`, not `go-arch-lint`
  or depguard: it needs only the standard library and runs in
  `go test ./...`, so no new tool joins `make test`.

## Exceptions

`internal/` predates the layers and is split by topic. `structure_test.go`
lists each of these packages with the module imports it had on adoption, so
only new ones fail:

- `internal/cli` imports the root package and every package below.
- `internal/agents`, `internal/backlog`, `internal/git`, `internal/skills`
  and `internal/templates` import no module package.

Each move item deletes its own entries: `git` and `templates` move into
`adapters/out/`; `backlog`, `skills` and `agents` split across the layers;
`cli` moves into `adapters/in/` last, once its wiring moves into `cmd/qbs`.
