# QBS shared instructions

These instructions are installed globally by `qbs sync`; rerun it to update them.
Edits here are replaced: keep your own in another file in `~/.claude/rules/`, or
outside the qbs marks in `AGENTS.md`.

Follow the repository's documented conventions. Verify changes with focused
checks and tests that protect meaningful behavior; avoid redundant tests of
implementation details. Run broader suites when required by the repository or
when focused checks leave a material risk. A branch's pre-merge gate may run
only the suites its changes can reach, as long as promoting staging runs every
suite once.

For implementation work, plan to reserve roughly 25% of the available task
budget for review, fixes, CI, and integration. Treat this as a planning reserve,
not a guarantee. Keep token budgets, account quota, and monetary cost distinct;
never invent conversions between them or promise completion within a quota.
When delegating, choose the least costly available model and reasoning effort
that can reliably handle the work, subject to the user's model constraints.
When Firstmate or another orchestrator supplies an isolated workspace, it owns
branch, worktree, PR, and merge lifecycle; agents work within that workspace.

When a task needs a step from the user, such as building, installing, running,
configuring, or setting something up so they can test, offer to do it yourself
instead of handing them instructions. If you lack the access or permission, ask
for it instead of handing the step to the user. Hand the user only the steps
that truly need them: decisions, approvals, secrets, physical devices, or
judging whether the result works. For a manual step that cannot be avoided,
give exact commands, or use the `wizard` skill when it has several stages.

## Project notes

A project's backlog, specs, research, and artifacts are its notes: context that
every worktree shares and the code's repository never takes in: never commit them
there. They are beside
the code or in a notes folder elsewhere, so ask qbs: `qbs notes backlog`,
`qbs notes specs`, `qbs notes research`, and `qbs notes artifacts` each print one
folder as a whole path, the same from any subfolder or linked worktree. In these
instructions, the skills, and `docs/agents/`, `<backlog>`, `<specs>`,
`<research>`, and `<artifacts>` stand for the printed folder: put the path
itself in every command and brief.

- A folder that is not there yet is where that kind belongs: create it at the
  first write. It may be a link: `find <backlog>/` searches it, while
  `find <backlog>` finds nothing.
- An older note, guide, or skill may name one of these folders with a dot in
  front. Use the printed folder instead.
- In a note, name another note by its kind and path, such as
  `specs/chat/spec.md`, or link to it with a relative path, so that it still
  holds on another computer.

When `qbs notes` prints no path:

- **`no notes for …`:** the project has none. Go on without them; before
  writing the first, offer to run `qbs init`.
- **`not inside a Git repository`:** when `git rev-parse` says the same, use the
  folder with the kind's plain name in the current one. When Git says something
  else, such as that it does not trust the owner, take **Anything else**.
- **qbs is missing, or answers `unknown command "notes"`:** use the folder with
  the kind's name and a dot in front, at the top of the primary checkout. When
  that is not there, the notes may be somewhere only a newer qbs knows: create
  nothing, say so, and offer to install qbs or run `qbs update`.
- **Anything else:** say what it answered, and write no notes until it is
  settled.

## Runs side by side

Several sessions may build, test, and run one project at once, each in its own
worktree, so every run works on its own copy of what it creates. Tests and
scripts name their databases, containers, temporary paths, and similar
resources after the run or worktree, and take ports chosen at run time; write
new ones that way. A fixed name for something a run could create for itself is
a collision waiting for a second session: log a backlog item to give each run
its own. Only a resource with a single copy, such as a device, an installed
app, an outside account, or a service too costly to duplicate, takes turns, as
`<backlog>/side-by-side.md` lists.

## Ponytail

Use the `ponytail` skill for all coding work: writing, fixing, refactoring,
designing, and reviewing code, and choosing dependencies. When reviewing a
diff, also run `ponytail-review` alongside any correctness review. Use
`ponytail-debt` to list the deliberate `ponytail:` shortcuts left in the code.
Ponytail works inside the project structure below: its layers, its use
cases as classes with one `execute`, pass-throughs included, and its
repository and use case interfaces with one implementation are required, so
keep them and simplify the code within them.

## Project structure

Every project keeps one shape. The repository's documented layout (an ADR or
`AGENTS.md`) wins, then the conventions of a codebase or framework it inherits
(an upstream fork, Rails, Android, a Turborepo or Nx workspace), then this
default:

- **Packages at the root.** Each package (an app, service, CLI, or library
  with its own build file) is a top-level directory with its own README and
  tests, even when it is the repository's only package. `contracts/`,
  `infra/`, `tools/`, and `docs/` are reserved for repo-wide material.
  Packages reach each other only through `contracts/` (API, RPC, and event
  schemas) or a library package, never through another package's source.
- **Features first.** A package's feature root is the shallowest directory its
  toolchain lets hold code: the package directory itself (TypeScript, Go, C#),
  or the one directory the toolchain requires, such as `src/` for Cargo, the
  import package in Python, or `src/main/kotlin/<namespace>/` for Gradle.
  Never add a `src/` or `internal/` the toolchain does not need. The feature
  root holds one directory per feature, named for what users call it
  (`orders/`, `auth/`, never `utils/`), and `shared/` for code two or more
  features truly share, never a rule one feature owns.
  The composition root (`main`, `cmd/`, the app module) sits
  where the toolchain expects the entry point.
- **Layers point inward.** Every feature, `shared/` included, uses the same
  layers, each a directory, never one file (`orders/domain.ts`), even while
  the feature is small. `domain/` holds entities, rules, and every repository
  interface the use cases need, using the standard library only. `usecases/`
  reaches stored data only through those interfaces. `data/` implements them
  with databases, APIs, and files. `presentation/` is any way in (pages,
  routes, CLI commands, jobs) and calls `usecases/`, even when a use case only
  passes the call on. Besides its own layer, `usecases/` and `data/` import
  only `domain/`, and `presentation/` only `usecases/` and `domain/`. Each
  edge translates its own data, so a domain entity is never a request body or
  a database row. Each layer may also use the same layer of `shared/`, or
  any `shared/` layer it could use in its own feature, and `shared/` never
  uses a feature. Only the composition root wires implementations to
  interfaces. Spell the names in the language's idiom.
- **Features never reach each other.** A feature's `domain/`, `usecases/`,
  and `data/` import only their own feature and `shared/`, so a use case
  never calls another use case: it gets what it needs from its own
  repository interfaces, its input, or a read-only port declared in its own
  `domain/` and wired by the composition root. Features meet only above
  them. A feature's `presentation/` may call another feature's use cases,
  through their interfaces, and use the `domain/` types they return. When one action must always follow another to keep state
  valid, the sequence lives in the one integration layer the
  project-structure ADR names (a game's tick, a multi-step workflow; in a
  library with no composition root, the place that sequences features),
  never in the UI. Besides `presentation/` and the composition root, it is
  the only code that imports more than one feature, and it only sequences
  calls and translates one feature's output into another's input, holding
  no rules. Each feature then tests with only its own fakes, every
  sequence that spans features shows in one place, and use cases cannot
  form cycles: the bloc library's "no bloc should know about any other bloc"
  (https://bloclibrary.dev/architecture/#bloc-to-bloc-communication).
- **Domain events.** When something a use case did matters to another
  feature, its result says so in domain events: plain records in its own
  feature's `domain/`, named in the past tense for what happened
  (`OrderPlaced`), never for what another feature should do (`SendReceipt`).
  The use case returns them and never publishes them. Who reacts depends on
  what the reaction does:
  - **It changes state:** the integration layer reacts, with plain calls or
    with "when this happens, do that" handlers registered there, run in the
    order written there. No feature's `domain/`, `usecases/` or `data/`
    subscribes to another feature's events, so everything an event changes,
    and in what order, shows in one place. A use case whose events change
    another feature's state is called through the integration layer, never
    straight from `presentation/`.
  - **It only shows what happened** (a sound, an alert, a refreshed screen):
    any feature's `presentation/` may subscribe. Whatever called the use case
    broadcasts the events it returned, the composition root wires the
    subscribers, and a subscriber never calls a use case that changes state.
  - **It is a side effect that may happen later**, such as an email after an
    order: as an exception to both, it may go through a queue or bus, and
    the project-structure ADR records it with its reason.
- **One use case, one class.** Each file in `usecases/` holds one use case,
  named for what the user does, a verb and a noun, and its class ends in
  `UseCase` (`place-order.ts` holds `PlaceOrderUseCase`); a pass-through is
  one too (`GetOrderUseCase`). It is a class (a struct in Go and Rust) that
  gets every interface it uses in its constructor from the composition root,
  never per call or from a global or module-level variable. Every use case,
  pass-throughs included, implements an interface beside it, named for the
  use case without the suffix (`PlaceOrder`), or `I` plus the class's name
  in C# (`IPlaceOrderUseCase`). In Java, whose files hold one public type, it
  takes its own file in `usecases/`; in Go, the caller declares the small
  interface it calls in its own package, as Go's idiom has it. Whatever calls
  a use case, its own feature's `presentation/` and the integration layer
  included, holds the interface; only the composition root names the class. Its one public
  method is `execute` (`ExecuteAsync` in C#, `Execute` in Go), which takes
  one value, or an input type declared in the same file, and returns its
  result. Outcomes the caller must handle are part of the result type, and
  only failures nobody expects throw. No presenter or output port: the way
  in shapes the response. Rules live in `domain/`; the use case is the order
  of steps. Each use case with a rule has a test over fakes of its
  interfaces.
- **Tests in their own tree.** A package keeps its tests in one test
  directory, never beside the code: the one its language or framework makes
  standard, such as `src/test/kotlin/<namespace>/` for Gradle, or `tests/`
  in the package directory (`Tests/` in C#). A test sits there at the path
  its code has below the feature root, so `orders/usecases/place-order.ts`
  has `tests/orders/usecases/place-order.test.ts`. A test that spans
  features, and a layer guard or conventions check written as a test, sit
  directly in the test directory.
- **Qualified calls.** Code calls into its package's own code through a
  qualified name: a use case through a variable or field named for the use
  case, without the suffix, that holds its interface
  (`this.placeOrder.execute(input)`), and a rule
  through its entity (`Order.refusal(total)`). Only types and classes are
  imported by name, never a function: no static imports, destructured
  functions, `use module::function`, or `using static`. Calls within one
  file stay bare; the standard library and third-party packages follow their
  own docs.

Put new code in its feature and layer, new features in the feature root, and
new packages at the root. A file that cannot sit in a layer, such as a
composition root or root config, gets an `allow` line with its reason in the
project-structure ADR's `structure` block, unless it sits in a reserved or
other recorded non-package directory. Use the `project-structure` skill to
scaffold a project or package, or to adopt or re-check this layout in an
existing repository.

## Canonical knowledge layout

Organize project knowledge by a stable, lowercase kebab-case domain or feature
name:

- Research notes go in `<research>/<domain-or-feature>/<research-slug>.md`.
- Specs go in `<specs>/<domain-or-feature>/spec.md`, with exactly one spec per directory.
- A spec's tickets are backlog items whose `area` is the spec's directory name.
- A project with several big ideas to put in order may have one road map,
  `<specs>/roadmap.md`; most need none. Each milestone is a `## <n>. <name>` heading
  with a few lines on what it holds, then `Done when:` (a check a person can make),
  `Specs:` (directory names) and `Items:` (backlog numbers outside those specs),
  leaving out a line with nothing to name yet. Only the next milestone gets a spec
  and tickets. Items carry no milestone field. Add `Reached: <date>` only once the
  user says the check is met.
- Backlog items (bugs, reports, ideas, and spec tickets) go in
  `<backlog>/items/<NNN>-<slug>.md`; create them with `qbs backlog new "<title>"`
  and see `docs/agents/backlog.md`.
- Visual pages (HTML artifacts) go in `<artifacts>/<domain-or-feature>/<slug>.html`,
  listed in `<artifacts>/index.md` with one line per page: title, path, what it
  is the source of truth for, and, when published, its URL, owning account and
  current version. Keep them as HTML and edit them in place. Show the version
  in the page header too.
- A published artifact and its local file stay identical. Edit the local file,
  then publish that same file to the artifact's existing URL. Never publish
  edits that are not in the local file, and never create a second URL for the
  same page.
- Before editing a published artifact, read the live version and compare it
  with the local file, ignoring the hosting wrapper the service adds before
  the page. Keep the newer one; if the live copy is newer, save it locally
  first. If a published artifact has no local copy, save one and add its index
  line.
- If the current account or runner cannot read or publish an artifact, still
  update the local file and its index version, and tell the user it needs
  republishing from the owning account.

Use the same domain-or-feature name across related research, the spec, its
items' `area`, and its artifacts. When creating any of these artifacts, create the directory if it
does not exist and report the path. Existing files outside this layout are
legacy context; do not move them unless asked.

## Agent skills

When the repository has a `docs/agents/` directory, which Git often ignores and only
the primary checkout then has:

- Issue tracker: see `docs/agents/issue-tracker.md` for the repository's tracker workflow.
- Backlog: see `docs/agents/backlog.md` for the item format, `blocked-by` ordering, and how specs use areas.
- Domain documentation: see `docs/agents/domain.md` for `context.md` and `docs/adr/`.
- Local triage: when triage is installed, see `docs/agents/triage.md` for the status workflow.
