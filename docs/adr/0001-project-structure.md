# Project structure

qbs adopts the QBS project structure (the `project-structure` skill). Its code
is moving out of the layer-first `internal/` tree into features under `qbs/`.
The backlog items with `area: project-structure` move one feature each.

## Map

The repository holds one owned package, `qbs/`, which builds the `qbs`
command. `qbs/` is a directory of the Go module `github.com/apourman/qbs`,
whose `go.mod` is at the root.

| Directory | Kind or role |
| --- | --- |
| `qbs/` | The package. Its features sit directly in it. `workspace/`, `skills/` and `agents/` have moved in; `backlog/` and `selfupdate/` are still in `internal/`. `workspace/data/templates/canonical/instructions.md` is the QBS standard that `qbs sync` installs. Each feature holds `domain/`, `usecases/`, `data/` and `presentation/`, leaving out a layer with no code. `qbs/cmd/qbs/main.go` is the composition root. It wires the data layer into the use cases the CLI runs, and holds the release version stamped with `-X main.version`. |
| `internal/` | Legacy layer-first code (`domain/`, `app/`, `adapters/in/`, `adapters/out/`), waiting to move into features in `qbs/` |
| `docs/` | Reserved: repo-wide docs and these ADRs |
| `tools/` | Reserved: `tools/check-structure.sh`, plus the release and local-update scripts |
| `.agents/` | The skill catalog, embedded into the binary by the root `builtin_skills.go` |
| `.github/` | CI workflows |
| `.specs/` | Feature specs |

## Deviations

- **`go.mod` stays at the repository root**, not in `qbs/`. If it moved,
  the module path would change and releases would need `qbs/vX.Y.Z` tags.
  Those tags would break self-update, which downloads from
  `releases/download/v<version>/`, and would mean changing release-please,
  GoReleaser and the release scripts. The root Go package also stays,
  because `go:embed` reaches only its own directory and below. The catalog
  in `.agents/skills` is therefore embedded from the root, and the root
  package imports no other module package.
- **Each Go layer is a directory**, never one file per layer. A directory
  is one Go package, and the layer guard reads package imports. A layer
  with no code is left out.
- **The layer guard is a Go test**, `structure_test.go`, not `go-arch-lint`
  or depguard. It needs only the standard library and runs in
  `go test ./...`, so `make test` needs no new tool.
- **Tests may cross layers.** A test may import packages from any layer to
  check them working together, such as an inbound adapter's test saving
  through a real outbound store. A domain test may import more than the
  standard library. The layer guard reads each package's non-test imports
  only.
- **While features move,** the guard treats each `internal/` layer as its
  feature layer: `internal/domain` as `domain`, `internal/app` as
  `usecases`, `internal/adapters/out` as `data` and `internal/adapters/in`
  as `presentation`. Between `internal/` and `qbs/` it checks only that
  layers point inward, so features can move one at a time.
