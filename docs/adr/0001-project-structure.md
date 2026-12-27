# Project structure

qbs adopts the QBS project structure (the `project-structure` skill): one
package at the root, with features first inside it.

## Map

The repository holds one owned package, `qbs/`, which builds the `qbs`
command. `qbs/` is a directory of the Go module `github.com/apourman/qbs`,
whose `go.mod` is at the root.

| Directory | Kind or role |
| --- | --- |
| `qbs/` | The package. Its features sit directly in it. They are `workspace/`, `skills/`, `agents/`, `backlog/`, `overview/` (every project's work and notes on one page, for `qbs app`), `leftovers/` (what old sessions left, for `qbs clean`) and `selfupdate/`. `workspace/data/templates/canonical/instructions.md` is the QBS standard that `qbs sync` installs. Each feature holds `domain/`, `usecases/`, `data/` and `presentation/`, leaving out a layer with no code. Repository interfaces sit in each feature's `domain/`, implemented by `data/`. `qbs/cmd/qbs/` is the composition root. `main.go` wires the data layer into the features' use cases and commands, and holds the release version stamped with `-X main.version`. `run.go` routes each command to its feature's `presentation/`. Features never import each other outside `presentation/`, which reaches another feature's use case through an interface it declares (`backlog/presentation`'s `Workspace`). `overview/` reads backlog items through a port in its own `domain/`, and shows a project's board through a function its `presentation/` declares; `cmd/qbs/overview.go` wires both to `backlog/`. `shared/presentation/` holds the styles, Markdown renderer and local-only guard the two web pages share. qbs has no integration layer. `leftovers/` and `overview/` have the standard use case shape: one `...UseCase` per file, held by `presentation/` through an interface. The features before it still hold their use case structs, not yet one `...UseCase` per file: Backlog 073 reshapes them. |
| `docs/` | Reserved: repo-wide docs and these ADRs |
| `tools/` | Reserved: `tools/check-structure.sh`, `tools/check-readmes.sh`, plus the release and local-update scripts |
| `.agents/` | The skill catalog, embedded into the binary by the root `builtin_skills.go` |
| `.github/` | CI workflows |

## Deviations

- **`go.mod` stays at the repository root**, not in `qbs/`. If it moved,
  the module path would change and releases would need `qbs/vX.Y.Z` tags.
  Those tags would break self-update, which downloads from
  `releases/download/v<version>/`, and would mean changing release-please,
  GoReleaser and the release scripts. The root Go package also stays,
  because `go:embed` reaches only its own directory and below. The catalog
  in `.agents/skills` is therefore embedded from the root, and the root
  package imports no other module package.
- **The layer guard is a Go test**, `structure_test.go`, not `go-arch-lint`
  or depguard. It needs only the standard library and runs in
  `go test ./...`, so `make test` needs no new tool.
- **Tests still sit beside the code.** The standard keeps them in one test
  directory, `qbs/tests/`, at the path of the code they test. 11 of the 27
  sit in the package they test, so they can use its unexported names and
  need reworking. Backlog 094 moves them, and decides whether
  `qbs/cmd/qbs/`'s move too, since `package main` cannot be imported. The
  repo-wide tests, `structure_test.go` among them, sit at the root.
- **Tests may cross layers.** A test may import packages from any layer to
  check them working together, such as a `presentation/` test saving
  through a real `data/` store. A domain test may import more than the
  standard library. The layer guard reads each package's non-test imports
  only.

## Structure block

The root check reads this block. `qbs/` is the one package, with its
features directly in it. Every file outside a feature's layer needs an
`allow` line with its reason; hidden paths (`.agents/`, `.github/`) and the
reserved directories need none.

```structure
package qbs/
allow qbs/cmd/** the composition root
allow qbs/README.md the package README
allow *.md repository docs: README, CHANGELOG, CONTRIBUTING, INSTALL
allow Makefile the build, test and release commands
allow VERSION the release version, stamped into the binary
allow release-please-config.json release-please configuration
allow go.mod the Go module root stays at the repository root (see Deviations)
allow go.sum module checksums, beside go.mod
allow builtin_skills.go the root package embeds .agents/skills (see Deviations)
allow structure_test.go repo-wide test: the layer guard
allow check_structure_test.go repo-wide test: the root check
allow check_readmes_test.go repo-wide test: the README check
allow forgejo_api_test.go repo-wide test: the ship-staged Forgejo helper
```
