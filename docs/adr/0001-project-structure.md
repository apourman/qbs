# Project structure

qbs adopts the QBS project structure (the `project-structure` skill): one
package at the root, with features first inside it.

## Map

The repository holds one owned package, `qbs/`, which builds the `qbs`
command. `qbs/` is a directory of the Go module `github.com/apourman/qbs`,
whose `go.mod` is at the root.

| Directory | Kind or role |
| --- | --- |
| `qbs/` | The package. Its features sit directly in it. They are `workspace/`, `skills/`, `agents/`, `backlog/`, `overview/` (Home, with every project's work and notes, for `qbs app`), `projects/` (making a new project: its folders, its Forgejo and GitHub repositories, and what the user sets up for them), `leftovers/` (what old sessions left, for `qbs clean`) and `selfupdate/`, beside `workflows/`, the integration layer (see below). `workspace/data/templates/canonical/instructions.md` is the QBS standard that `qbs sync` installs. Each feature holds `domain/`, `usecases/`, `data/` and `presentation/`, leaving out a layer with no code. Repository interfaces sit in each feature's `domain/`, implemented by `data/`, except where Exceptions says otherwise. `qbs/cmd/qbs/` is the composition root. `main.go` wires the data layer into the features' use cases and commands, and holds the release version stamped with `-X main.version`. `run.go` routes each command to its feature's `presentation/`. Features never import each other outside `presentation/` and `workflows/`. `presentation/` reaches another feature's use case through an interface it declares (`backlog/presentation`'s `Workspace`; `skills/presentation` is an exception). `overview/` reads backlog items through a port in its own `domain/`, and shows a project's board through a function its `presentation/` declares; `cmd/qbs/overview.go` wires both to `backlog/`. `qbs backlog` opens the board in `qbs app` through a function `backlog/presentation` declares, which `cmd/qbs/main.go` wires to `overview/`. `shared/presentation/` holds the styles, Markdown renderer and local-only guard the two web pages share. `projects/` has no `presentation/`: its screens, New project and Setup, are in `overview/`'s page. `agents/`, `leftovers/`, `overview/`, `projects/` and `workflows/` have the standard use case shape: one `...UseCase` per file, held by `presentation/` through an interface. The other features predate it (see Exceptions). `qbs/tests/` is the test directory. |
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
  `go test ./...`, so `make test` needs no new tool. It sits at the root until
  Backlog 094 moves it to `qbs/tests/`, beside the conventions check,
  `qbs/tests/conventions_test.go`.
- **The integration layer, `qbs/workflows/`, holds one sequence:** making a
  project. `CreateProjectUseCase` runs `projects/`'s steps, `workspace/`'s init
  and `backlog/`'s create in the order each needs the one before, and holds no
  rules. It takes `workspace/` and `backlog/` by the shape they have today, not
  one `Execute` each, until Backlog 105 and 107 reshape them. `qbs sync` stays
  out of it: it installs the skills, the agents and the shared instructions in
  turn, from `skills/presentation`, but no install needs another one's result,
  and stopping between two leaves each feature valid.
- **`CreateProjectUseCase` takes a `Report` callback** and calls it as each
  step starts and ends, because the page ticks the steps off while they run. A
  failed step reaches the caller only that way. `ConnectGitHubUseCase` takes a
  `ShowCode` callback, because the user needs the code while it waits for them.
- **Tests still sit beside the code.** The standard keeps them in one test
  directory, `qbs/tests/`, at the path of the code they test. 11 of the 27
  sit in the package they test, so they can use its unexported names and
  need reworking. Backlog 094 moves them, and decides whether
  `qbs/cmd/qbs/`'s move too, since `package main` cannot be imported. New
  tests go in `qbs/tests/` now. Tests of the repository rather than the
  package (the scripts in `tools/`, the skills, the untracked context) stay at
  the root.
- **Tests may cross layers.** A test may import packages from any layer to
  check them working together, such as a `presentation/` test saving
  through a real `data/` store. A domain test may import more than the
  standard library. The layer guard reads each package's non-test imports
  only.

## Exceptions

No import crosses a layer or a feature the wrong way, so the layer guard has no
exceptions. These files break the use case rule. The conventions check lists
the same ones, and fails when a new file breaks the rule or a listed one no
longer does:

- `backlog/usecases/backlog.go`: three use cases in `Service`. Backlog 107.
- `selfupdate/usecases/update.go`: a function type and no use case; the rules
  and steps are in `selfupdate/data/`. Backlog 108.
- `skills/usecases/catalog.go`: five use cases in `Catalog`. Backlog 106.
- `workspace/usecases/init.go` and `workspace/usecases/instructions.go`: three
  use cases in `Service`. Backlog 105.

No check sees these:

- `selfupdate/` has no `domain/`. Backlog 108.
- `workspace/` reaches most of its sources through function fields, not
  interfaces in `domain/`. Backlog 105.
- `skills/presentation/` takes another feature's use case as a function field
  (`SyncInstructions`), not an interface it declares. Backlog 106.
- `backlog/presentation/` reads specs and item images from disk itself, and
  uses the domain's `Item` as its request and response body. Backlog 107.
- `backlog/domain/item.go` holds the item file format, which belongs in
  `backlog/data/`. Backlog 107.

## Structure block

The root check reads this block. `qbs/` is the one package, with its
features directly in it. Every file outside a feature's layer needs an
`allow` line with its reason; hidden paths (`.agents/`, `.github/`) and the
reserved directories need none.

```structure
package qbs/
integration qbs/workflows/ making a project runs projects, workspace and backlog in order
allow qbs/cmd/** the composition root
allow qbs/README.md the package README
allow qbs/tests/** the tests and the conventions check
allow *.md repository docs: README, CHANGELOG, CONTRIBUTING, INSTALL, THIRD_PARTY_NOTICES
allow LICENSE qbs's MIT licence
allow Makefile the build, test and release commands
allow VERSION the release version, stamped into the binary
allow release-please-config.json release-please configuration
allow go.mod the Go module root stays at the repository root (see Deviations)
allow go.sum module checksums, beside go.mod
allow builtin_skills.go the root package embeds .agents/skills (see Deviations)
allow structure_test.go move: Backlog 094, the layer guard to qbs/tests/; the repo-wide tests stay
allow check_structure_test.go repo-wide test: the root check
allow check_readmes_test.go repo-wide test: the README check
allow forgejo_api_test.go repo-wide test: the ship-staged Forgejo helper
allow licence_test.go repo-wide test: borrowed skills carry their authors' licence
```
