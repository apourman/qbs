---
name: project-structure
description: Scaffold a project or package in the QBS project structure (packages at the root, layers pointing inward), or adopt that structure in an existing repository by classifying its packages, recording an ADR, adding dependency linters that block new violations, and logging the moves as backlog items. Use when starting a project or package, or when a repository's layout should be brought in line.
---

# project-structure

The standard itself is the **Project structure** section of the QBS shared
instructions: packages at the root, `domain` ← `application` ← `adapters`,
wired by a composition root, with the repository's and any inherited
conventions taking precedence. This skill applies it in one of two modes:

- **New**: an empty repository, or a new package in any repository.
- **Adopt**: a repository that already has code.

## Per-language reference

| Language | Package layout | Linter that enforces inward layers |
| --- | --- | --- |
| Go | `internal/{domain,app,adapters/in,adapters/out}`, `cmd/<name>/main.go` | `go-arch-lint`, or `depguard` in golangci-lint |
| TypeScript | `src/{domain,application,adapters/in,adapters/out}`, `src/main.ts` | dependency-cruiser (`setup-ts-deep-modules` wires it) |
| Python | `src/<pkg>/{domain,application,adapters/in,adapters/out}`, `__main__.py` | import-linter `layers` contract |
| Kotlin, Android | `:domain`, `:data` (out), `:presentation` (in), `:app` modules | Gradle module dependencies, plus Konsist |
| C#, .NET | `<Name>.Domain`, `<Name>.Application`, `<Name>.Adapters`, `<Name>.Host` projects | project references, plus NetArchTest |
| Rust | `domain`, `application`, `adapters` crates or modules, `main.rs` | crate dependencies in the workspace |

Where layers are separate modules, projects, or crates, the build already
refuses an outward dependency; add the linter only for layers that are plain
folders. A package of a few hundred lines keeps its layers as files rather
than folders until it outgrows them.

## New

1. **Shape.** Take the packages and their languages from the user's request;
   ask only for what is missing. One package needs no `contracts/`; add it
   when a second package has to talk to the first.
2. **Create.** For each package: a top-level directory, its build file made
   by the language's own init tool (`go mod init`, `npm init`, `uv init`,
   `gradle init`, `dotnet new`, `cargo new`), the layer directories from the
   table, and an entry point in the composition root. Create the reserved
   directories only once something goes in them.
3. **Enforce.** Add the linter for each package whose layers are folders, and
   run it in the repository's test or CI command.
4. **Record.** Write `docs/adr/<NNNN>-project-structure.md`, numbered after
   the last ADR: the packages, their languages, and any deviation from the
   standard with its reason. Run `update-readmes` for the new directories.

Done when every package builds, its tests and linter pass, and the ADR names
every top-level directory.

## Adopt

Adopting moves no code. It maps the repository, agrees the target with the
user, guards against new drift, and queues the moves.

1. **Map.** List the top-level directories and the build files under them.
   Sort each package into one kind:
   - **Inherited**: code that follows an upstream's or framework's own
     conventions, such as a fork of another project. It keeps those
     conventions inside its boundary.
   - **Yours inside a host**: your own project living within an inherited
     one. It uses the inward layers with the host's naming and tools.
   - **Yours**: everything else. It takes the full standard.

   Map existing repo-wide directories to the reserved names (`docker/` serves
   as `infra/`, `scripts/` as `tools/`) instead of renaming them. Note real
   gaps: loose source with no build file, stray build output at the root, a
   package importing another package's source. Done when every top-level
   directory has a kind or a reserved role.
2. **Agree.** Show the map as a table (directory, kind or role, gaps) and ask
   the user to confirm or correct it.
3. **Record.** Write `docs/adr/<NNNN>-project-structure.md` from the agreed
   map. For each inherited package, write a short `AGENTS.md` in its
   directory naming the conventions it follows and where they are documented,
   so agents working there follow them.
4. **Guard.** Add the linter for each package of yours whose layers are
   folders. List today's violations as explicit exceptions in its config,
   each named in the ADR, so only new violations fail.
5. **Queue.** Log one backlog item per move with `qbs backlog new`, `area:
   project-structure`, ordered with `blocked-by` where one move needs another
   first. Each item removes its exceptions from the linter config.

Done when the ADR and any `AGENTS.md` files are written, the linters run with
their exceptions, and every gap from step 1 is either an exception, a logged
item, or recorded in the ADR as accepted.
