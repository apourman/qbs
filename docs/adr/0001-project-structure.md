# Project structure

qbs adopts the QBS project structure (the `project-structure` skill): packages
at the root, with features first inside them.

## Map

The repository is qbs, and holds it in three packages: the core has the rules, and each
front end over it only presentation. `core/`, `cli/` and `app/` are directories of one Go
module, `github.com/apourman/qbs`, whose `go.mod` is at the root, and build one program,
`qbs`. `app/windows/` is the Windows window, a Go module and a program of its own
([ADR 0002](0002-windows-window.md)). It imports nothing of the others: they meet in
`contracts/`.

| Directory | Kind or role |
| --- | --- |
| `core/` | What qbs does: every feature's `domain/`, `usecases/` and `data/`, and no `presentation/`. The features are `workspace/`, `skills/`, `agents/`, `backlog/`, `notes/` (where a project's notes are, see below, changing them, keeping their versions, moving them out of the code folder, where Claude keeps its memories, and the loose notes of no project), `overview/` (Home, with every project's work and notes, and a project's releases, for `qbs app`), `projects/` (making a new project: its folders, its Forgejo and GitHub repositories, what the user sets up for them, keeping a project's code saved there, [ADR 0007](0007-forgejo.md), and [bringing one in](0010-bringing-in.md) from elsewhere), `leftovers/` (what old sessions left, for `qbs clean`), `sandboxes/` (making small virtual machines ready for agents, [ADR 0005](0005-sandboxes.md)), `forgejo/` (the code server that comes with qbs, [ADR 0007](0007-forgejo.md)), `lanes/` (the chat of each project, [ADR 0008](0008-chat.md), and the workers that build things in them, [ADR 0006](0006-workers.md)), `usage/` (the tokens Claude Code and Codex used, from their logs, for `qbs usage`) and `selfupdate/` (replacing qbs with a release, and asking GitHub for the latest one when the user clicks), beside `workflows/`, the integration layer (see below). `workspace/data/templates/canonical/instructions.md` is the QBS standard that `qbs sync` installs. Repository interfaces sit in each feature's `domain/`, implemented by `data/`. `overview/` reads backlog items through a port in its own `domain/`. `shared/data/` holds the environment features start Git in and the limit on how much of a project's items and notes is read, how the large files of Git LFS are found and checked, and how a qbs program file is asked which version it is and put in the place of an earlier one, how two programs take turns, and what a project's card says and how that is changed. It also starts sandboxes and talks to them, which lanes and Forgejo both need. It says which Git all of qbs runs, and fetches one for a computer without it ([ADR 0011](0011-git.md)). `selfupdate/` and `overview/` both take files from qbs's own releases, so the interface to those, the check on what they hold and which of two is older are in `shared/domain/`, and GitHub behind it in `shared/data/`. `skills/`, `agents/` and `workspace/` each compare what they installed with what this qbs ships, and answer with the same `Part` of `shared/domain/`, as `overview/` does when it replaces its Windows window; the page puts those answers together, and an update brings each part up to date by them (see below). Every feature has the standard use case shape: one `...UseCase` per file, held by a front end through an interface. `core/tests/` is the test directory. |
| `cli/` | The commands: a feature's `presentation/` and no other layer, named as in the core. `notes/` is `qbs notes`, `lanes/` is `qbs workers`, `projects/` is `qbs save` and `qbs bring`, and `forgejo/` is `qbs git-credential`, which Git runs. It reaches a use case, of any feature, through an interface it declares (`backlog/presentation`'s `FindBacklog`, `skills/presentation`'s `InstallAgents` and `SyncInstructions`). `shared/presentation/` is the filter that keeps printed names from steering the terminal. `cli/cmd/qbs/` is the composition root and builds `qbs`. `main.go` wires the data layer into the use cases and commands, and holds the release version stamped with `-X main.version`. `run.go` routes each command to its feature. `overview.go` wires the page. `cli/tests/` is the test directory; `cli/tests/cmd/qbs/` holds the tests that build the real program and run it, those of its page included. |
| `app/` | What opens from the icon. The page is `presentation/` only: `overview/` is the workshop, which is Home, with the first start, a project's page, New project, Bring one in, Setup and the notes with their editor ([ADR 0003](0003-notes-editor.md)) and versions, `backlog/` a project's board, `lanes/` what both show of workers and chats, as elements of a page, those of a lane beside others included, for which it answers for all projects at once, with the page of a project's chat and the tools by which that chat itself comes in, which `RunChatUseCase` knows as a port, `Toolbox` ([ADR 0008](0008-chat.md)), and `shared/` the styles, Markdown renderer, icon and local-only guard the two have in common. It is a library, and `cli/cmd/qbs/` alone imports it. `overview/` shows a board through a function it declares, which `cli/cmd/qbs/overview.go` wires to `backlog/`. `app/tests/` is the test directory, for the page in one process. |
| `app/windows/` | The package of the Windows window. It has two features. `page/` is the page of qbs that it shows: `domain/` says what may be shown, `usecases/` opens it, `data/` asks the qbs beside the window, or one in WSL, for its address, and `presentation/` is the Wails window and keeps it to one. `links/` keeps the window on qbs and opens links to other sites in the user's browser. `app/windows/cmd/qbs-window/` is the composition root, with the icon and the words in the file's properties. `app/windows/tests/` is the test directory; `app/windows/tests/cmd/qbs-window/` holds the tests of the built program, and of its links in a window of the test's own, which run on Windows. |
| `contracts/` | Reserved: what programs say to each other. `contracts/app-address.md` is the line `qbs app --address` prints for another program, `contracts/window-start.md` how the Windows window is started, `contracts/finish-update.md` how one version of qbs has another finish an update, `contracts/restart.md` how it has that one take its place, and `contracts/release-notes.md` the "What's new" part that a GitHub release begins with. |
| `docs/` | Reserved: repo-wide docs and these ADRs |
| `tools/` | Reserved: `tools/check-structure.sh`, `tools/check-readmes.sh`, the release, window-build and local-update scripts, `tools/editor/`, from which `tools/build-editor.sh` makes the editor of the notes, `tools/build-secret-rules.sh`, which makes the rules that tell keys in notes, and `tools/testkit/`, what the tests of several packages share, which only tests import: `machine/`, a computer to run qbs on, `browser/`, and `sandboxes/`, which puts `msb/`, `claude/`, `codex/` and `opencode/`, stand-ins for the programs that run and are workers, in place |
| `.agents/` | The skill catalog, embedded into the binary by the root `builtin_skills.go` |
| `.github/` | CI workflows |

## Who may import what

- `core/` imports neither `cli/` nor `app/`.
- The features of `cli/` and `app/` import only the core's `usecases/` and `domain/`, never
  its `data/`, and never another feature's `presentation/`.
- Only `cli/cmd/qbs/` imports `app/`. The commands say what they need of it through
  interfaces of their own, and `app/` never imports `cli/`.
- Inside the core, features never import each other outside `workflows/`.

`qbs app` is cut in two. `cli/` reads the arguments, picks the port, listens and prints
the address. It then hands what it listens on to one call, `ServePage`, and `app/` answers from
there: the guard that keeps others out, and the page. After an update from the page, `app/` also
has the new qbs take over what it listens on (`StartSuccessorUseCase`), and `cli/` goes on with that
instead of listening anew (`TakePlaceUseCase`). Both are `overview/`'s, since they are about the
running app, and `contracts/restart.md` is what the two versions agree on. `qbs backlog` opens its board in
`qbs app` through a function it declares (`OpenBoard`), which `cli/cmd/qbs/main.go` wires to
`overview/`'s command.

## Where a project's notes are

`notes/`'s `FindNotesUseCase` alone decides it, and answers with the `Notes` of
`shared/domain/`. Notes are beside the code, in folders whose names start with a dot or in
links, or in the notes folder, in a folder with the project's name and its card. A card that
says `notes: here` and names the project's own code folder counts first, so that a stray folder
beside the code hides nothing. New project writes that line, and so do moving a project's
notes and bringing a project in. Without it those beside the code count first, so a project that was not moved stays where
it was. `projects/` writes the card and looks whose it is, and `notes/` reads it and, at a move,
changes it, so both are in `shared/data/`. `notes/` also writes it back, from what its versions
remember, when the project's folder in the notes folder was deleted. `workspace/`,
`overview/`, `leftovers/` and `lanes/` each declare `FindNotes` in their own `domain/`, a port that only
reads, and `cli/cmd/qbs/` gives them all that use case. `qbs notes` prints its answer for
agents and scripts. Nothing else in qbs joins a project's folder with the name of a note
folder, except `projects/`, which makes the folders of a new project in the notes folder and
for code that was only started says whether the notes beside it are kept, and
clears empty folders and old links there, and `workspace/`, which
hides them from Git and gives a worktree its own when a project has its notes beside its code.

The other use cases of `notes/` open, save, make, rename and delete one note, and move a loose one to a project. They reach the
files through `Files`, a port that `cli/cmd/qbs/` gives the folders that `FindNotesUseCase`
found, and its `KeptFiles`, which keeps a version before and after each change. What notes were
is behind `History`, one for each project and one for the loose notes, and `Histories`, all of them
([ADR 0004](0004-note-versions.md)). `app/`'s `overview/` runs `KeepVersionsUseCase` every minute.
Where notes are saved besides is behind `Server`, a port that `cli/cmd/qbs/` gives `projects/`'s
Forgejo and GitHub, and what may be saved of each project behind `Copy`
([ADR 0008](0008-saving-notes.md)). `SaveNotesUseCase` runs every two minutes.
`overview/` only reads notes, to list, search and show them.

`MoveNotesUseCase` takes a project's notes to the notes folder. It copies them, looks at every
file in both places until they are the same, and writes the card last, so that a move that is cut
off leaves the old notes in use. What it copied is remembered in `~/.config/qbs/moves/`, a file
for each project, until the old folder goes (`LetOldNotesGoUseCase`) or is used again
(`MoveNotesBackUseCase`). `Bring`, in `domain/`, says for each of the three which files to copy, so that
a note written in either place meanwhile is not lost: where both have a version, both are kept.

`KeepMemoriesUseCase` copies what Claude remembers in the same way, with a record of its own in
`~/.config/qbs/memories/`, and then has Claude's settings name the new folder
([what changes](../claude-memories.md)). Those settings are behind `ClaudeSettings`, the only code that
changes them. `FindNotesUseCase` reads them, so the page shows the memories that Claude uses.
`UseOldMemoriesUseCase` puts them back.

Loose notes belong to no project. They are the Markdown and HTML files of the notes folder
that new projects go to, outside every project's folder there: one at the top with a card or
with a `backlog`, `specs`, `research`, `artifacts` or `memory` in it. New ones go to
`Loose notes/`, and nothing that was there is moved or renamed. `notes/` alone says which they
are (`Shelf`), and `overview/` asks through a port of its own, `FindLooseNotes`. The page names
them by `:notes` where a note has its project, a name that no project is listed under, and the
use cases that change them take paths that begin with `loose/`, as a project's begin with a note
folder. No name given on the page puts one into a project's folder, or makes a folder a
project's.

## Deviations

- **`notes/`'s port `Server` also writes**: it makes a repository and sends notes to it, and `projects/`
  implements it. The sign-in and the address of Forgejo and GitHub belong to `projects/`, and a
  sequence in `workflows/` would have to know what `notes/` alone decides, which notes may go where
  ([ADR 0008](0008-saving-notes.md)).
- **`ServeProjectUseCase` tells how serving came on through a function in its input**, `Settled`, and
  not in its result: it returns only when the project is not served any more.
- **The core is a package that others import**, not one reached through `contracts/`, and
  `cli/` and `app/` have no `domain/`, `usecases/` or `data/`. Every rule is in the core, so
  the commands and the page show the same thing. A front end's `presentation/` holds the
  interfaces of the core's use cases.
- **`app/windows/` is a package inside a package**, where a package is a top-level directory.
  The window opens from the same icon as the page, and shows it. It has a `go.mod` of its own,
  so that Wails stays out of qbs's, and Go leaves such a directory out of the module around it.
- **One `go.mod`, at the repository root**, for `core/`, `cli/` and `app/`. A module of its
  own would need release tags with its directory in front, and a `replace` would break
  `go install ...@version`. Such tags would also break self-update, which downloads from
  `releases/download/v<version>/`, and would mean changing release-please, GoReleaser and the
  release scripts. With one module the compiler stops only cycles, so the layer guard checks
  who imports what. The root Go package also stays, because `go:embed` reaches only its own
  directory and below. The catalog in `.agents/skills` is therefore embedded from the root,
  and the root package imports no other. `THIRD_PARTY_NOTICES.md` and `LICENSE` are embedded
  there too, since qbs puts them beside what it installs.
- **The layer guard is a Go test**, `layers_test.go`, not `go-arch-lint` or depguard. It needs
  only the standard library and runs in `go test ./...`, so `make test` needs no new tool. It
  sits at the root, beside the conventions check, `conventions_test.go`, because both span the
  three packages.
- **`app/windows/` has a guard and a conventions check of its own**,
  `app/windows/tests/structure_test.go` and `app/windows/tests/conventions_test.go`, much
  like those at the root: a test of one module cannot import from the other.
- **The integration layer, `core/workflows/`, holds these sequences:** making a
  project, which starts the Forgejo that comes with qbs first where the code goes there, saving a
  project that there is in it, updating from the page, finishing an update, making a backlog item of a loose
  note, what a worker means for its backlog item, removing a project, bringing one in, bringing back code and notes from their copies, and choosing the Forgejo qbs
  works with, which [ADR 0007](0007-forgejo.md) describes. `MakeItemOfNoteUseCase` reads the note, adds the item with `backlog/`'s create and then
  deletes the note, so that a failure loses nothing. `CreateProjectUseCase` runs `projects/`'s steps, `workspace/`'s init,
  `notes/`'s keeping of Claude's memories, `overview/`'s restore (the name may be of a removed project) and `backlog/`'s
  create in the order each needs the one before, and holds no rules. `SaveInForgejoUseCase`
  asks `forgejo/` whose Forgejo there is, starts the one that comes with qbs unless the user has
  their own, and has `projects/` save the project. What is sent by itself after work is brought
  in is no such step: `SendBroughtWorkUseCase` looks for it. `qbs sync`
  stays out of it: it installs the skills, the agents and the
  shared instructions in turn, from `cli/skills/presentation`, but no install needs
  another one's result, and stopping between two leaves each feature valid.
  `FinishUpdateUseCase` is there because an update has to go on past a part that
  fails, and the page is to run the same steps. It alone says which parts an
  update has, and in which order: `overview/`'s Windows window, `skills/`,
  `agents/`, then `workspace/`'s shared instructions. Each feature decides whether
  its part is installed, behind or changed. The installed qbs runs it for the older one that replaced itself, as
  `contracts/finish-update.md` describes, which is `selfupdate/`'s part.
  `UpdateEverythingUseCase` is what the page's Update button runs: `selfupdate/`'s
  check says which release was offered, then it replaces qbs and hands over to the
  installed one. A use case never calls another, so that order stands here. `qbs update`
  runs the last two itself, since it takes any version and words each outcome for a terminal.
  The restart after it is no step of that sequence: it waits until the page asks for it, and
  for whatever else qbs was asked. So `app/overview/presentation/serve.go` lets go of the Forgejo
  beside qbs just before it, and takes that back when the restart fails: both are about the port
  and the background work of the server that runs there, which no use case has.
  `GiveItemToWorkerUseCase`, `PassOnToWorkerUseCase`, `BuildItemUseCase`, `BringInItemUseCase`,
  `CheckItemUseCase`, `LeaveItemUseCase` and `ChangeItemsListUseCase` read or change an item with `backlog/`
  before or after a step of `lanes/`, whose events and answers say when. Bringing in and checking then have
  the chat go on with its list ([ADR 0008](0008-chat.md#working-through-the-backlog)). `GiveTaskToWorkerUseCase` starts a worker on something that is in no backlog, and
  then has it work. `CarryOnUseCase` has all that was interrupted in a lane go on, workers with their items first.
  `LeaveInterruptedWorkUseCase` leaves it, and opens the items of those that had made nothing.
  `AskLaneUseCase` answers `backlog/`'s own question, a port in its `domain/`, whether anything in the lane
  keeps an item from being done ([ADR 0006](0006-workers.md)).
  `BringInProjectUseCase` runs `projects/`'s steps for code and picked files, then `notes/`'s for the notes and
  what Claude remembers, and `LookAtOriginalUseCase` asks both features what there is to bring in.
  `RemoveProjectUseCase` takes the project off `overview/`'s list and then clears its lane.
- **`lanes/` declares `KeepNotes`, a port that does not only read.** `notes/` keeps versions through it right
  before a sandbox gets the notes. That is in the middle of what `Rooms.Open` does, for a worker and for a
  check of the chat alike, and it changes no note ([ADR 0006](0006-workers.md)).
- **`lanes/` declares `CodeServer`, which writes too**: it gets what is new into the project before a worker starts.
  `projects/` implements it, since how qbs signs in to a server belongs there ([ADR 0007](0007-forgejo.md)). That is in
  the middle of what `Code.Newest` and `Code.Pack` do.
- **`CreateProjectUseCase` takes a `Report` callback** and calls it as each
  step starts and ends, because the page ticks the steps off while they run. The two
  that update take one too, for what they do at the moment, and `BringInProjectUseCase` and `SaveProjectUseCase` as well. A
  failed step reaches the caller only that way. `ConnectGitHubUseCase` takes a
  `ShowCode` callback, because the user needs the code while it waits for them.
- **Two tests of the composition root sit beside it.** The tests of
  `cli/cmd/qbs/` are in `cli/tests/cmd/qbs/`, where they build the real
  program and run it. Two stay in `package main`, which no other package can
  import, in `copy_wait_test.go`: they need no pause before a new project looks
  again for its code on GitHub. The real program waits long enough to add a
  minute to every run: `TestNewProjectDropsACopySwitchedOffAfterAFailure` and
  `TestNewProjectWaitsForGitHubToTakeTheKey`.

  Tests of the repository rather than one package (the guard, the scripts in
  `tools/`, the skills, the untracked context) sit at the root.
- **Tests may cross layers.** A test may import packages from any layer to
  check them working together, such as a `presentation/` test saving
  through a real `data/` store. A domain test may import more than the
  standard library. The layer guard reads each package's non-test imports
  only.

## Exceptions

None. The layer guards check every import, and the conventions check every file in
`usecases/`; none excuses a file.

## Structure block

The root check reads this block. Every package has its features directly in
it. Every file outside a feature's layer needs an
`allow` line with its reason; hidden paths (`.agents/`, `.github/`) and the
reserved directories need none.

```structure
package core/
integration core/workflows/ making a project runs forgejo, projects, workspace, notes, overview and backlog in order; saving a project runs forgejo and projects; updating from the page runs selfupdate; finishing an update runs overview, skills, agents and workspace; a loose note becomes an item with notes and backlog, read as overview reads one; a worker's item runs backlog and lanes; removing a project runs overview and lanes; bringing one in runs projects, notes and overview; bringing it back from its copies runs those and forgejo; choosing a Forgejo runs sandboxes, forgejo and projects
allow core/README.md the package README
allow core/tests/** the tests
package cli/
allow cli/cmd/qbs/** the composition root
allow cli/README.md the package README
allow cli/tests/** the tests
package app/
allow app/README.md the package README
allow app/tests/** the tests
package app/windows/
allow app/windows/cmd/** the composition root, with its icon and its file properties
allow app/windows/README.md the package README
allow app/windows/go.mod the window's own Go module
allow app/windows/go.sum module checksums, beside go.mod
allow app/windows/tests/** the tests
allow *.md repository docs: README, CHANGELOG, CONTRIBUTING, INSTALL, THIRD_PARTY_NOTICES
allow LICENSE qbs's MIT licence
allow Makefile the build, test and release commands
allow tools/editor/package.json what the editor of the notes is made from; only its bundle is part of qbs (ADR 0003)
allow VERSION the release version, stamped into the binary
allow release-please-config.json release-please configuration
allow go.mod the Go module root stays at the repository root (see Deviations)
allow go.sum module checksums, beside go.mod
allow builtin_skills.go the root package embeds .agents/skills, the licence and the notices (see Deviations)
allow layers_test.go repo-wide test: the layer guard
allow conventions_test.go repo-wide test: the conventions check
allow structure_test.go repo-wide test: shared context is untracked
allow notes_folders_test.go repo-wide test: the skills and shared instructions ask qbs where the notes are
allow check_structure_test.go repo-wide test: the root check
allow check_readmes_test.go repo-wide test: the README check
allow build_window_test.go repo-wide test: the script in tools/ that builds the window
allow beta_test.go repo-wide test: the scripts in tools/ that name and publish a beta
allow forgejo_api_test.go repo-wide test: the ship-staged Forgejo helper
allow licence_test.go repo-wide test: borrowed skills and every built-in module carry their licences
allow editor_test.go repo-wide test: the bundle in the page is made from tools/editor, and the notices name it
```
