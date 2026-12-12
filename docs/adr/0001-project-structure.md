# Project structure

qbs adopts the QBS project structure (the `project-structure` skill) where
its code already is, guards against new drift, and moves the rest through
backlog items with `area: project-structure`.

## Map

The repository is one owned package: the Go module
`github.com/apourman/qbs`, which builds the `qbs` command.

| Directory | Kind or role |
| --- | --- |
| `cmd/` | Composition root: `cmd/qbs/main.go` wires the outbound adapters into the app use cases the CLI runs, and holds the release version stamped with `-X main.version` |
| `internal/` | The package's code, layered as `domain/`, `app/`, `adapters/in/`, `adapters/out/` |
| `docs/` | Reserved: repo-wide docs and these ADRs |
| `tools/` | Reserved: `tools/check-structure.sh`, plus the release and local-update scripts |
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
- **Tests may cross layers.** A test may import packages from any layer to
  check them working together, such as an inbound adapter's test saving
  through a real outbound store, and a domain test may import more than the
  standard library. The layer guard reads each package's non-test imports
  only.
