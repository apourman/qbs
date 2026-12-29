# Project structure

qbs adopts the QBS project structure (the `project-structure` skill): packages
at the root, with features first inside them.

## Map

The repository holds two owned packages. `qbs/` builds the `qbs` command. It is
a directory of the Go module `github.com/apourman/qbs`, whose `go.mod` is at
the root. `window/` builds the Windows window, and is a Go module of its own
([ADR 0002](0002-windows-window.md)). Neither imports the other: they meet in
`contracts/`.

| Directory | Kind or role |
| --- | --- |
| `qbs/` | The package. Its features sit directly in it. They are `workspace/`, `skills/`, `agents/`, `backlog/`, `overview/` (Home, with every project's work and notes, for `qbs app`), `projects/` (making a new project: its folders, its Forgejo and GitHub repositories, and what the user sets up for them), `leftovers/` (what old sessions left, for `qbs clean`), `usage/` (the tokens Claude Code and Codex used, from their logs, for `qbs usage`) and `selfupdate/`, beside `workflows/`, the integration layer (see below). `workspace/data/templates/canonical/instructions.md` is the QBS standard that `qbs sync` installs. Each feature holds `domain/`, `usecases/`, `data/` and `presentation/`, leaving out a layer with no code. Repository interfaces sit in each feature's `domain/`, implemented by `data/`. `qbs/cmd/qbs/` is the composition root. `main.go` wires the data layer into the features' use cases and commands, and holds the release version stamped with `-X main.version`. `run.go` routes each command to its feature's `presentation/`. Features never import each other outside `presentation/` and `workflows/`. `presentation/` reaches another feature's use case through an interface it declares (`backlog/presentation`'s `FindBacklog`, `skills/presentation`'s `InstallAgents` and `SyncInstructions`). In `overview/` and `backlog/`, `presentation/` holds the command, `qbs app` and `qbs backlog`, and `presentation/page/` the web page. The command reads the arguments, picks the port, listens and prints the address, and then hands what it listens on to the page through an interface it declares (`ServePage`), so neither imports the other. `overview/` reads backlog items through a port in its own `domain/`, and shows a project's board through a function its page declares; `cmd/qbs/overview.go` wires both to `backlog/`. The other way, `qbs backlog` opens that board in `qbs app` through a function `backlog/presentation` declares (`OpenBoard`), which `cmd/qbs/main.go` wires to `overview/presentation`. `shared/presentation/` holds the styles, Markdown renderer and local-only guard the two web pages share, and the filter that keeps printed names from steering the terminal, and `shared/data/` the environment features start Git in and the limit on how much of a project's items and notes is read. `selfupdate/` and `overview/` both take files from qbs's own releases, so the interface to those and the check on what they hold are in `shared/domain/`, and GitHub behind it in `shared/data/`. `projects/` has no `presentation/`: its screens, New project and Setup, are in `overview/`'s page. Every feature has the standard use case shape: one `...UseCase` per file, held by `presentation/` through an interface. `qbs/tests/` is the test directory. |
| `core/`, `cli/` | The packages `qbs/` is being split into. |
| `window/` | The package of the Windows window. It has two features. `page/` is the page of qbs that it shows: `domain/` says what may be shown, `usecases/` opens it, `data/` asks the qbs in WSL for its address, and `presentation/` is the Wails window and keeps it to one. `links/` keeps the window on qbs and opens links to other sites in the user's browser. `window/cmd/qbs-window/` is the composition root, with the icon and the words in the file's properties. `window/tests/` is the test directory; `window/tests/cmd/qbs-window/` holds the tests of the built program, and of its links in a window of the test's own, which run on Windows. |
| `contracts/` | Reserved: what programs say to each other. `contracts/app-address.md` is the line `qbs app --address` prints for another program, and `contracts/window-start.md` how qbs starts the Windows window. |
| `docs/` | Reserved: repo-wide docs and these ADRs |
| `tools/` | Reserved: `tools/check-structure.sh`, `tools/check-readmes.sh`, plus the release, window-build and local-update scripts |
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
  package imports no other module package. `THIRD_PARTY_NOTICES.md` is embedded
  there too, since qbs puts it beside the window it installs.
- **The layer guard is a Go test**, `qbs/tests/structure_test.go`, not
  `go-arch-lint` or depguard. It needs only the standard library and runs in
  `go test ./...`, so `make test` needs no new tool. It sits beside the
  conventions check, `qbs/tests/conventions_test.go`.
- **`window/` has a guard and a conventions check of its own**,
  `window/tests/structure_test.go` and `window/tests/conventions_test.go`, much
  like those of `qbs/`: a test of one module cannot import from the other.
- **The integration layer, `qbs/workflows/`, holds one sequence:** making a
  project. `CreateProjectUseCase` runs `projects/`'s steps, `workspace/`'s init,
  `overview/`'s restore (the name may be of a removed project) and `backlog/`'s
  create in the order each needs the one before, and holds no rules. `qbs sync`
  stays out of it: it installs the skills, the agents and the
  shared instructions in turn, from `skills/presentation`, but no install needs
  another one's result, and stopping between two leaves each feature valid.
- **`CreateProjectUseCase` takes a `Report` callback** and calls it as each
  step starts and ends, because the page ticks the steps off while they run. A
  failed step reaches the caller only that way. `ConnectGitHubUseCase` takes a
  `ShowCode` callback, because the user needs the code while it waits for them.
- **Two tests of the composition root sit beside it.** The tests of
  `qbs/cmd/qbs/` are in `qbs/tests/cmd/qbs/`, where they build the real
  program and run it. Two stay in `package main`, which no other package can
  import, in `copy_wait_test.go`: they need no pause before a new project looks
  again for its code on GitHub. The real program waits long enough to add a
  minute to every run: `TestNewProjectDropsACopySwitchedOffAfterAFailure` and
  `TestNewProjectWaitsForGitHubToTakeTheKey`.

  `qbs/tests/machine/` holds what both sets of tests share. Tests of the
  repository rather than the package (the scripts in `tools/`, the skills, the
  untracked context) stay at the root.
- **Tests may cross layers.** A test may import packages from any layer to
  check them working together, such as a `presentation/` test saving
  through a real `data/` store. A domain test may import more than the
  standard library. The layer guard reads each package's non-test imports
  only.

## Exceptions

None. The layer guards check every import, and the conventions check every file in
`usecases/`; none excuses a file.

## Structure block

The root check reads this block. Both packages have their features directly in
them. Every file outside a feature's layer needs an
`allow` line with its reason; hidden paths (`.agents/`, `.github/`) and the
reserved directories need none.

```structure
package core/
allow core/tests/** the tests
package cli/
allow cli/tests/** the tests
package qbs/
integration qbs/workflows/ making a project runs projects, workspace, overview and backlog in order
allow qbs/cmd/** the composition root
allow qbs/README.md the package README
allow qbs/tests/** the tests
package window/
allow window/cmd/** the composition root, with its icon and its file properties
allow window/README.md the package README
allow window/go.mod the window's own Go module
allow window/go.sum module checksums, beside go.mod
allow window/tests/** the tests
allow *.md repository docs: README, CHANGELOG, CONTRIBUTING, INSTALL, THIRD_PARTY_NOTICES
allow LICENSE qbs's MIT licence
allow Makefile the build, test and release commands
allow VERSION the release version, stamped into the binary
allow release-please-config.json release-please configuration
allow go.mod the Go module root stays at the repository root (see Deviations)
allow go.sum module checksums, beside go.mod
allow builtin_skills.go the root package embeds .agents/skills and the notices (see Deviations)
allow layers_test.go repo-wide test: the layer guard
allow conventions_test.go repo-wide test: the conventions check
allow structure_test.go repo-wide test: shared context is untracked
allow check_structure_test.go repo-wide test: the root check
allow check_readmes_test.go repo-wide test: the README check
allow build_window_test.go repo-wide test: the script in tools/ that builds the window
allow forgejo_api_test.go repo-wide test: the ship-staged Forgejo helper
allow licence_test.go repo-wide test: borrowed skills and the released window carry their licences
```
