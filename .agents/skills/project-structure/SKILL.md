---
name: project-structure
description: Apply the QBS project structure. Use when scaffolding a new project or package, when adopting the structure in an existing repository, or when re-checking a repository that adopted it before.
---

# project-structure

The standard is the **Project structure** section of the QBS shared
instructions. This skill applies it in one of two modes:

- **New**: an empty repository, or a new package in any repository.
- **Adopt**: a repository that already has code, including one that adopted
  the structure before.

Both modes record the outcome in `docs/adr/<NNNN>-project-structure.md`,
numbered after the last ADR, and update it when it already exists. The ADR
lists every top-level directory, reserved ones included, as `` `<dir>/` ``
with its role, and holds the `structure` block; the root check (below) reads
both.

## Per-language reference

Names follow each language's idiom (C# spells them `Domain/`, `UseCases/`);
the features and layers are the same everywhere. Each toolchain links its
worked example, and [the examples index](examples/README.md) lists them all.

| Toolchain | Feature root | Composition root | Guard |
| --- | --- | --- | --- |
| [TypeScript, Node](examples/typescript.md) | the package directory | `main.ts` | dependency-cruiser |
| [TypeScript, Angular](examples/typescript.md) | the package directory, set as `sourceRoot` in `angular.json` | `main.ts`, `app.config.ts` | dependency-cruiser |
| [Go](examples/go.md) | the package directory, next to `go.mod` | `cmd/<name>/main.go` | `go-arch-lint`, or `depguard` in golangci-lint |
| [Python](examples/python.md) | the import package, `<package>/<import_name>/` | `__main__.py` | import-linter `forbidden` contracts |
| [Kotlin](examples/kotlin.md), [Java](examples/java.md) | `src/main/<kotlin or java>/<namespace>/` | the application class | Konsist or ArchUnit |
| [Android](examples/kotlin.md) | `app/src/main/kotlin/<namespace>/`; a large app may give each feature its own `:feature:<name>` module | the `Application` class in `:app` | Konsist, plus Gradle module dependencies |
| [C#, .NET](examples/csharp.md) | the project directory | `Program.cs` | NetArchTest |
| [Rust](examples/rust.md) | `src/`, where each layer's module file is `<layer>/mod.rs` (`orders/domain/mod.rs`, not the 2018 style's `orders/domain.rs`), so the layer stays one directory, and an `allow` line covers each feature's own `mod.rs` (`allow app/src/*/mod.rs feature modules`) | `main.rs` or `lib.rs` | a test that checks each module's `use crate::` paths |
| [Godot (GDScript)](examples/godot.md) | the project directory, `res://`, next to `project.godot` | `main.gd` on the main scene | a test that checks the classes and `res://` paths each script and scene names |
| Any other (shell, PowerShell, …) | the package directory | where the toolchain expects its entry point | a test that checks each file's imports or calls, written as [the examples index](examples/README.md#another-language) describes |

**Guarding a package.** Every guard enforces the same rule set. Inside a
feature, each layer imports its own layer and only these:

| Layer | May import | The guard rejects |
| --- | --- | --- |
| `domain/` | the standard library | `usecases/`, `data/`, `presentation/`, third-party packages |
| `usecases/` | `domain/` | `data/`, `presentation/` |
| `data/` | `domain/` | `usecases/`, `presentation/` |
| `presentation/` | `usecases/`, `domain/` | `data/` |

Between features, two rules hold. Only `presentation/` imports another
feature, and only that feature's `usecases/` and `domain/`: a feature's
`domain/`, `usecases/` and `data/` never import another feature, so a use
case never calls another use case. And `shared/` never uses a feature;
each layer may use the same layer of `shared/`, or any `shared/` layer it
could use in its own feature. The composition root and the integration
layer the ADR names (below) are the only code exempt from the first rule;
a guard excludes the integration directory from it (a `pathNot`, an
ignored import, a skipped feature in its test). A
guard is complete when its config or test names every rejected pair in the
table and both rules between features: presentation → data is the pair most
often left out. A guard reads imports, so it cannot see that
`presentation/` holds another feature's use case through an interface
rather than the concrete class; review keeps that. Where features or
layers are separate modules, projects, or crates, the build is the guard:
keep their declared dependencies within those rules. Where they are
folders, add the linter in the Guard column and run it in the repository's
test or CI command. [The examples](examples/README.md) show one feature,
its guard, and its conventions check end to end in each main language: give
every package that shape, in its own language's idiom.

**Use cases.** Each file in `usecases/` holds one use case, named for what
the user does, a verb and a noun, with `UseCase` after it
(`PlaceOrderUseCase`): a class (a struct in Go and Rust) that gets every
interface it uses in its constructor and has one public method, `execute`,
from the interface beside it that every caller holds (in Go, the caller
declares it); only the composition root names the class. Calls into the package's own code go through a qualified name
(`this.placeOrder.execute(input)`, `Order.refusal(total)`), so only types
and classes are imported by name. The shared instructions hold the full
rules. Beside its guard, every package has a conventions check: a test that
fails when a file in `usecases/` is not one class named for the use case
and ending in `UseCase` that implements its interface (Go's caller-declared
interface aside), when that class's one
public method is not `execute`, or when the package's own code imports a function by name. In
each language:

| Toolchain | A use case and its interface | The import the conventions check rejects |
| --- | --- | --- |
| TypeScript | `place-order.ts`: `export interface PlaceOrder`, `export class PlaceOrderUseCase implements PlaceOrder`, `execute` | a lowercase name in braces from a relative path (`import { refusal } from "../domain/order"`) |
| Go | `place_order.go`: `type PlaceOrderUseCase struct`, `Execute(ctx, in)`; the caller declares `type PlaceOrder interface` in its own package | a dot import (`import . "…"`); Go qualifies every other call by its package |
| Python | `place_order.py`: `class PlaceOrder(Protocol)`, `class PlaceOrderUseCase(PlaceOrder)`, `execute` | `from <own package> import` a lowercase name or `*` |
| Kotlin, Java | `PlaceOrderUseCase.kt`: `interface PlaceOrder`, `class PlaceOrderUseCase : PlaceOrder`; Java's one public type per file puts `interface PlaceOrder` in `PlaceOrder.java` beside `PlaceOrderUseCase.java`; `execute` | Java's `import static` of the package's own code; in Kotlin, an import of it that ends in a lowercase name or `*` |
| C#, .NET | `PlaceOrderUseCase.cs`: `interface IPlaceOrderUseCase`, `sealed class PlaceOrderUseCase(IOrderStore orders, IReceipts receipts) : IPlaceOrderUseCase`, `ExecuteAsync` | `using static` of the package's own code |
| Rust | `place_order.rs`: `pub trait PlaceOrder`, `pub struct PlaceOrderUseCase`, `impl PlaceOrder for PlaceOrderUseCase`, `fn execute(&self, …)` | a `use crate::…` path that ends in a lowercase name or `*`, inside braces too; a rule is called through its type (`Order::refusal(total)`) |
| Godot (GDScript) | `place_order_use_case.gd`: `class_name PlaceOrderUseCase`, `extends PlaceOrder`; a script's one `class_name` puts `@abstract class_name PlaceOrder` in `place_order.gd` beside it; `execute` | a script `preload`ed into a lowercase name, or a function held in a variable (`var refuse := Order.refusal`); GDScript has no import of a function, so a call goes through its class (`Order.refusal(total)`) |

**Tests.** Tests sit as the shared instructions say under **Tests in their
own tree**: one test directory, never beside the code, each test at its
code's path below the feature root. One `allow <test directory>/**` line
covers it. No script checks this, since the standard directory differs by
toolchain: list the package's test files yourself and judge each against the
package's test directory and its code's path. A test beside the code or
anywhere else is wrong: move it when writing it, and queue the move when
adopting. In each language:

| Toolchain | Test directory | `PlaceOrderUseCase`'s test |
| --- | --- | --- |
| TypeScript | `tests/` | `tests/orders/usecases/place-order.test.ts` |
| Go | `tests/` | `tests/orders/usecases/place_order_test.go`, in package `usecases_test`; it reaches exported names only |
| Python | `tests/`, beside the import package | `tests/orders/usecases/test_place_order.py`, with pytest's `importlib` import mode |
| Kotlin, Java | `src/test/<kotlin or java>/<namespace>/` | `orders/usecases/PlaceOrderUseCaseTest.kt` |
| C#, .NET | `Tests/`, a test project | `Tests/Orders/UseCases/PlaceOrderUseCaseTests.cs` |
| Rust | `tests/` | `tests/orders/usecases/place_order.rs`, which the use case's file mounts with `#[cfg(test)] #[path = "…"] mod tests;` |
| Godot (GDScript) | `tests/` | `tests/orders/usecases/place_order_use_case_test.gd` |

In another language, apply the rules as far as it has classes and modules,
and write the check as a test. A conventions check is complete when one
planted break per rule fails it and the real code passes.

**The root check.** Copy [`check-structure.sh`](./check-structure.sh) to
`tools/check-structure.sh`, replacing an older copy, and add
`sh tools/check-structure.sh` to the repository's test command. It reads a
fenced `structure` block in the ADR, one line each:

- `package <dir>/ [<feature-root>/]` declares a package. Its feature root
  defaults to the package directory (`app/src/main/kotlin/<namespace>/` for
  Gradle).
- `inherited <dir>/ <reason>` declares a package that keeps its own layout.
- `integration <dir>/ <reason>` names the one integration layer, a
  directory in a package's feature root laid out in layers like a feature,
  that sequences several features' use cases where one action must always
  follow another (a game's tick, a multi-step workflow; in a library with no
  composition root, the place that sequences features). It may import other
  features, through their use cases' interfaces, and reads the domain events
  their results carry to call what follows; it holds no rules.
- `allow <pattern> <reason>` names a file that warrants living outside the
  layers: the composition root, root config, a package's build file and
  README. In patterns, `*` stays within one path segment and `**` spans
  segments.

The check fails when a top-level directory, committed or new, is missing
from the ADR; when a build file sits outside every declared or inherited
package (`infra/ansible/galaxy.yml`), so a new package lands only with a
recorded decision; and when a file in a declared package, or at the
repository root, sits outside a feature's layer directory with no `allow`
line, so a layer kept as one file (`orders/domain.ts`) fails too. A file
belongs to the deepest declared package containing it; a file in a recorded
directory that is not a package passes. Hidden and Git-ignored paths are
skipped.

The check also warns, without failing, when a file in a feature's
`domain/`, `usecases/` or `data/` names another feature's layer
(`orders/usecases/…` naming `billing/usecases`, `crate::billing::domain`,
`App.Billing.Data`), or a file in `presentation/` names another feature's
`data/` or `presentation/`. It matches names in the text, so it is a
pointer for review, not the guard; the integration layer is exempt. Each
warning is a crossing to record and queue (Adopt step 4).

## New

1. **Precedence.** Read the repository's ADRs and `AGENTS.md` files, and
   note any host framework or inherited codebase the package lives in. Where
   they set a layout, scaffold in that layout and its naming; the default
   fills only what they leave open. Done when you can name the convention
   each new directory follows.
2. **Shape.** Take the packages, their languages, and each package's first
   features from the user's request, asking only for what is missing. A
   repository with one app still gets a package directory for it. One
   package needs no `contracts/`; add it when a second package has to talk
   to the first. Done when every package has a name, a language, and at
   least one feature.
3. **Create.** For each package: a top-level directory; a build file from
   the language's own init tool, pointed at the feature root where the tool
   lets you choose (Angular's `sourceRoot`, `tsconfig.json`'s `include`)
   instead of the `src/` its init tool makes; the composition root; and a
   directory per feature with its four layer directories, never one file
   per layer; and the test directory, laid out like the feature root. Add `shared/` only once two features need the same code, and
   reserved directories only once something goes in them. Guard the package
   and give it its conventions check, as its language's example shows.
4. **Record.** Write the ADR: the packages, their languages and feature
   roots, and each deviation from the standard with its reason. In its
   `structure` block, give each package a `package` line (with its feature
   root when that is deeper than the package directory), and give each file
   the toolchain puts outside the layers an `allow` line with its reason:
   the composition root, build files and lockfiles, READMEs, root config.
   Install the root check. Run `update-readmes` for the new directories.

Done when every package builds, its guard and conventions check are
complete, you have checked that every test sits at its code's path in the
test directory, and its tests, its guard, its conventions check, and the
root check pass.

## Adopt

Adopting leaves the code where it is. It maps the repository, agrees the target with the
user, guards against new drift, and queues the moves.

1. **Map.** List the top-level directories and every build file at any
   depth (`git ls-files`). A build file marks a package whatever it builds,
   YAML included: an Ansible collection's `galaxy.yml`, a Helm chart's
   `Chart.yaml` or a Godot project's `project.godot` makes its directory a
   package. An existing project-structure
   ADR is an earlier run's answer, not a convention: sort every directory
   afresh against these definitions, and note each recorded call they
   contradict as a gap, with the reason the ADR gave. Sort each package into
   one kind:
   - **Inherited**: code that follows an upstream's, framework's, or
     toolchain's own conventions, such as a fork of another project, or an
     Ansible collection whose roles are its features. It keeps those
     conventions inside its boundary.
   - **Hosted**: your own project inside an inherited one. It puts features
     first with inward layers, using the host's naming and tools.
   - **Owned**: everything else. It takes the full standard.

   Map existing repo-wide directories to the reserved names (`docker/` serves
   as `infra/`, `scripts/` as `tools/`) instead of renaming them. Note real
   gaps: a package at the repository root instead of in its own directory,
   a package inside a reserved directory (`infra/ansible/`), code sorted by
   layer instead of by feature, a layer kept as one file
   (`orders/domain.ts`), a `src/` or `internal/` the
   toolchain does not need, a `common/` or `utils/` directory instead of `shared/`,
   a rule one feature owns kept in `shared/`, `shared/` using a feature, a use
   case calling another use case, a file outside `presentation/`, the
   integration layer and the composition root importing another feature, a
   use case with no interface or a caller holding the class instead, a
   sequence that must always run together left in the UI rather than the
   integration layer, a feature's `domain/`, `usecases/` or `data/`
   subscribing to another's events, or its `presentation/` doing so to change
   state other than for a side effect that may happen later and that the ADR
   records with its reason, loose
   source with no build file, stray build output at the root, a test that is
   not at its code's path in the package's test directory, a file in a
   package outside its features' layers (`orders/helpers.ts`), or loose at the
   repository root, a use case that is not one class named for what the user
   does plus `UseCase` with one `execute` (free functions, several in one
   file, a noun name such as `Records.cs`, a class without the suffix,
   `RunAsync`), the package's own functions imported by name, a package
   importing another package's source. Done when every top-level directory and
   every build file's directory has a kind or a reserved role.
2. **Agree.** Show the map as a table (directory, kind or role, gaps) and ask
   the user to confirm or correct it. Each recorded call the definitions
   contradict shows with its old reason, for the user to decide again.
3. **Record.** Write the ADR from the agreed map. Its `structure` block
   gives each hosted and owned package a `package` line (with its feature
   root when that is deeper than the package directory), and each inherited
   package an `inherited` line with its reason. Where today's crossings
   sequence several features for a rule (one action must always follow
   another), agree with the user one integration layer to move them to and
   give it an `integration` line. For each inherited package,
   write a short `AGENTS.md` in its directory naming the conventions it
   follows and where they are documented, so agents working there follow
   them.
4. **Guard.** Install the root check and run it. Give each file it lists
   an `allow` line at the narrowest pattern that covers it (a directory when
   the whole directory moves): a warranted file (CI, config, a repo-wide
   script) with its plain reason, and a file that should move with the
   reason `move:` and where it goes. Give each hosted and owned package a
   complete guard and its conventions check. Record each of today's crossings (a layer pointing
   outward, a feature's `domain/`, `usecases/` or `data/` importing another
   feature outside the integration layer, a `presentation/` reaching into another feature's `data/` or
   `presentation/`; the root check's warnings list the ones it can see) as
   its own named exception: one file and the layer it reaches
   (`orders/presentation/OrdersApi.cs → orders/data/`,
   `orders/usecases/PlaceOrderUseCase.cs → billing/usecases/`), in the linter config
   where there is one and in the ADR either way, so any new crossing fails.
   The ADR lists exceptions one per crossing; a sentence that lets a whole
   layer skip another is a rule change, not an exception, and needs the
   standard changed first. Record each file the conventions check fails
   today the same way: by name, in the check and in the ADR.
5. **Queue.** Log one backlog item per move, one per package with tests out of
   place, and one per feature with
   recorded crossings or use cases to reshape, with `qbs backlog new`, `area: project-structure`,
   ordered with `blocked-by` where one move needs another first, and write
   its number into the `move:` reasons of the `allow` lines and into the
   exceptions it covers (`move: Backlog 061, to orders/data/`). Each item
   names the use cases, their interfaces, and the `domain/` repository interfaces its feature needs:
   a use case for each way in that reads or writes data today, pass-throughs
   included, each a class named for what the user does plus `UseCase`, and an
   interface for each data source those use cases reach. Each item removes its
   `allow` lines and exceptions. Moving a package out of the repository root
   can change its install path, module path, or release tags; name that cost
   in the item.

Done when the ADR and any `AGENTS.md` files are written, the root check
passes, every hosted and owned package has a complete guard and
conventions check, every `move:` reason and every crossing and conventions
exception names its item, and every gap from step
1 is an exception, a logged item, or recorded in the ADR as accepted. Close
by listing the logged items: each move happens when its item is worked, for
example with `/backlog-session <NNN>`.
