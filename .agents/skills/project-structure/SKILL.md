---
name: project-structure
description: Apply the QBS project structure. Use when scaffolding a new project or package, or when adopting the structure in an existing repository.
---

# project-structure

The standard is the **Project structure** section of the QBS shared
instructions. This skill applies it in one of two modes:

- **New**: an empty repository, or a new package in any repository.
- **Adopt**: a repository that already has code.

Both modes record the outcome in `docs/adr/<NNNN>-project-structure.md`,
numbered after the last ADR, and update it when it already exists. The ADR
lists every top-level directory, reserved ones included, as `` `<dir>/` ``
with its role, since the root check reads that list.

## Per-language reference

Names follow each language's idiom; the layers are the same.

| Language | Package layout | Guard |
| --- | --- | --- |
| Go | `internal/{domain,app,adapters/in,adapters/out}`, `cmd/<name>/main.go` | `go-arch-lint`, or `depguard` in golangci-lint |
| TypeScript | `src/{domain,application,adapters/in,adapters/out}`, `src/main.ts` | dependency-cruiser (`setup-ts-deep-modules` wires it) |
| Python | `src/<pkg>/{domain,application,adapters/in,adapters/out}`, `__main__.py` | import-linter `layers` contract |
| Kotlin, Android | Android's own layout: `:domain` (use cases and ports too), `:data` (out), `:presentation` (in), `:app` | Gradle module dependencies, plus Konsist |
| C#, .NET | `<Name>.Domain`, `<Name>.Application`, `<Name>.Adapters` (`In/`, `Out/`), `<Name>.Host` projects | project references, plus NetArchTest |
| Rust | `domain`, `application`, `adapters` (`in`, `out`) crates or modules, `main.rs` | crate dependencies in the workspace |

**Guarding a package.** Where layers are separate modules, projects, or
crates, the build is the guard: it refuses a dependency that is not
declared, so keep each layer's declared dependencies pointing inward. Where
layers are plain folders, add the linter in the Guard column and run it in
the repository's test or CI command. A package of a few hundred lines keeps
its layers as files rather than folders until it outgrows them.

**The root check.** Copy [`check-structure.sh`](./check-structure.sh) to
`tools/check-structure.sh`, replacing an older copy, and add
`sh tools/check-structure.sh` to the repository's test command. It fails
when a top-level directory, committed or new, is missing from the ADR, so a
new package lands only with a recorded decision. Hidden and Git-ignored
directories are skipped.

## New

1. **Precedence.** Read the repository's ADRs and `AGENTS.md` files, and
   note any host framework or inherited codebase the package lives in. Where
   they set a layout, scaffold in that layout and its naming; the default
   fills only what they leave open. Done when you can name the convention
   each new directory follows.
2. **Shape.** Take the packages and their languages from the user's request,
   asking only for what is missing. One package needs no `contracts/`; add it
   when a second package has to talk to the first. Done when every package
   has a name and a language.
3. **Create.** For each package: a top-level directory, a build file from
   the language's own init tool, the layers, and an entry point in the
   composition root. Create reserved directories only once something goes
   in them. Guard the package.
4. **Record.** Write the ADR: the packages, their languages, and each
   deviation from the standard with its reason. Install the root check. Run
   `update-readmes` for the new directories.

Done when every package builds and its tests, its guard, and the root check
pass.

## Adopt

Adopting leaves the code where it is. It maps the repository, agrees the target with the
user, guards against new drift, and queues the moves.

1. **Map.** List the top-level directories and the build files under them.
   Sort each package into one kind:
   - **Inherited**: code that follows an upstream's or framework's own
     conventions, such as a fork of another project. It keeps those
     conventions inside its boundary.
   - **Hosted**: your own project inside an inherited one. It uses the
     inward layers with the host's naming and tools.
   - **Owned**: everything else. It takes the full standard.

   Map existing repo-wide directories to the reserved names (`docker/` serves
   as `infra/`, `scripts/` as `tools/`) instead of renaming them. Note real
   gaps: loose source with no build file, stray build output at the root, a
   package importing another package's source. Done when every top-level
   directory has a kind or a reserved role.
2. **Agree.** Show the map as a table (directory, kind or role, gaps) and ask
   the user to confirm or correct it.
3. **Record.** Write the ADR from the agreed map. For each inherited package,
   write a short `AGENTS.md` in its directory naming the conventions it
   follows and where they are documented, so agents working there follow
   them.
4. **Guard.** Install the root check and guard each hosted and owned
   package. Record today's outward
   dependencies as named exceptions, in the linter config where there is
   one and in the ADR either way, so only new ones fail.
5. **Queue.** Log one backlog item per move with `qbs backlog new`, `area:
   project-structure`, ordered with `blocked-by` where one move needs another
   first. Each item removes its exceptions.

Done when the ADR and any `AGENTS.md` files are written, the root check
passes, every hosted and owned package is guarded, and every gap from step 1 is an exception, a
logged item, or recorded in the ADR as accepted.
