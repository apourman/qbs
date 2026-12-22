---
name: setup-ts-deep-modules
description: Wire dependency-cruiser into a TypeScript package so its features keep the project-structure layers and only presentation/ reaches another feature, through its usecases/ and domain/. User-invoked.
---

# Setup TS Deep Modules

Make every feature of a TypeScript package a **deep module**: a lot of behaviour behind a small interface. In the QBS project structure a feature's interface is its `usecases/` and `domain/`; its `data/` and `presentation/` are hidden, and layers point inward. This skill installs [dependency-cruiser](https://github.com/sverweij/dependency-cruiser) and the rules that enforce that, then proves the rules bite. It guards the layout the `project-structure` skill creates; it does not create one.

For the vocabulary (deep module, interface, seam, depth), invoke the `codebase-design` skill and use its language throughout.

## The shape this enforces

```
<package>/                     a top-level directory with its own package.json
  main.ts                      composition root: the one file that wires data/ into the use cases
  .dependency-cruiser.cjs      the guard
  <feature>/                   named for what users call it (orders/, auth/)
    domain/                    entities, rules, repository interfaces: standard library only
    usecases/                  take the domain interfaces. With domain/, the feature's public surface
    data/                      implements the interfaces
    presentation/              a way in: calls usecases/, never data/
  shared/                      the same layers, used by several features
```

Features sit directly in the package directory: no `src/` the toolchain does not need. The package directory is the **feature root**, and the config's paths are relative to it.

Nine rules, all `error`. The first five cover the layer table in `project-structure`'s SKILL.md; its TypeScript example, `examples/typescript.md`, shows them inline.

1. **domain-imports-only-domain**: `domain/` imports no other layer.
2. **domain-uses-only-the-standard-library**: `domain/` imports no third-party package. An import of a package that is not installed reads as `unknown` to dependency-cruiser and passes; the typecheck catches it.
3. **usecases-reach-data-through-domain**: `usecases/` imports neither `data/` nor `presentation/`.
4. **data-implements-domain**: `data/` imports neither `usecases/` nor `presentation/`.
5. **presentation-calls-usecases**: `presentation/` never imports `data/`, even for a use case that only passes the call on.
6. **only-presentation-crosses-features**: a feature's `domain/`, `usecases/` and `data/` import no other feature, so a use case never calls another use case. The integration layer the project-structure ADR names, if any, gets a `pathNot` on this rule's `from`.
7. **presentation-meets-features-at-usecases-and-domain**: a feature's `presentation/` reaches another feature only through its `usecases/` and `domain/`, never its `data/` or `presentation/`. It holds another feature's use case through an interface beside it, which no rule can see; review keeps that.
8. **shared-uses-no-feature**: `shared/` imports no feature. Features may use `shared/`, as far as rules 1 to 5 allow.
9. **no-circular**: no dependency cycles.

Files at the package root (`main.ts`) match none of the layer rules, so the composition root may wire every layer.

## Steps

### 1. Detect the environment

- **Package manager**: `pnpm-lock.yaml` → pnpm, `yarn.lock` → yarn, `bun.lockb` → bun, else npm. Use it for every command below (`pnpm`/`yarn`/`npm run`/`bunx`).
- **Packages**: each top-level directory with a TypeScript `package.json`. With several, run steps 2 to 6 once per package.
- **Layout**: each package must already hold features directly in its directory, each with `domain/`, `usecases/`, `data/` and `presentation/` directories (a layer with no code may be left out; a layer is never one file, such as `orders/domain.ts`). If not, stop and run `project-structure` first (Adopt for existing code, New for a new package), then come back.
- **Existing config**: check the package for a `.dependency-cruiser.*` file. If one exists, do **not** overwrite it: merge the nine rules and the options in, and tell the user what you added.

**Done when:** package manager, packages, and existing-config status are known, and every package has features with layer directories.

### 2. Install dependency-cruiser

Install `dependency-cruiser` as a devDependency of each package with the detected package manager. The config reads type-only imports, so the package needs `typescript` installed too, as a TypeScript package already does.

**Done when:** `dependency-cruiser` is in the package's `devDependencies`.

### 3. Write the config

Copy [`dependency-cruiser.config.cjs`](./dependency-cruiser.config.cjs) to the package directory as `.dependency-cruiser.cjs`. The paths are relative to the feature root, so only a named exception (step 5) or the integration layer's `pathNot` (rule 6) ever edits it. Where the toolchain forces features into a deeper directory, put the config there and run the guard from there.

**Done when:** `.dependency-cruiser.cjs` exists in the package with the nine forbidden rules present.

### 4. Wire it into the checks

- Add a `lint:boundaries` script to the package's `package.json`: `depcruise --config .dependency-cruiser.cjs .`. It runs from the feature root.
- Fold it into the command that runs the package's tests or typecheck (a `test` / `check` / `ci` / `validate` script), so CI runs it. Do **not** touch `tsconfig` or add path aliases.
- If there is no such script, add `lint:boundaries` and tell the user to include it in CI.

**Done when:** `lint:boundaries` exists and runs as part of the same command as the package's tests or typecheck.

### 5. Prove the rules bite

This is the completion criterion for the whole skill: a config that doesn't fail on a violation is worthless.

1. Run `lint:boundaries`. It must **pass** on the real code. A failure is a real crossing: fix it, or record it as `project-structure` Adopt step 4 says, as one named exception per crossing (one file and the layer it reaches), in the config and in the ADR. Never loosen a rule.
2. In any feature, add two throwaway files: `data/probe.ts` containing `export const probe = 1;`, and `presentation/probe.ts` containing `import { probe } from "../data/probe"; export const shown = probe;`. Run `lint:boundaries` again; it must **fail** with `presentation-calls-usecases`. (This is the pair most often left out of a guard.)
3. Delete both files. Run once more, and it must **pass**.

**Done when:** you have observed a pass, then a fail on the planted import, then a pass again, and the probe files are gone. If item 2 does not fail, the rules are not wired correctly, so fix before finishing.

### 6. Document the convention

Add a short **Layers** section to the package's `README.md` (the `update-readmes` skill sets the README standard): the tree above in the package's own feature names, "only `presentation/` imports another feature, and only its `usecases/` and `domain/`", and how to run `lint:boundaries`. One sentence per rule is enough.

Then add a **context pointer** to it from the repo's agent-instructions file (`CLAUDE.md` if present, else `AGENTS.md`, creating `AGENTS.md` if neither exists). One line is enough, e.g. `Features keep the project-structure layers: see [orders-app/README.md](./orders-app/README.md#layers) before adding or importing one.` This is what makes an agent discover the boundary rule instead of tripping over it.

**Done when:** the package README has a Layers section, and the repo's `CLAUDE.md`/`AGENTS.md` links to it.

## Notes

- The config's `$1` back-reference (dependency-cruiser's group matching) is what lets a feature reach its own layers while another feature cannot. Don't flatten it into separate per-feature rules.
- Public vs private is decided by **layer**: `usecases/` and `domain/` are a feature's interface to other features' `presentation/`, `data/` and `presentation/` are private. A new feature needs no config change.
- **No barrel files.** `orders/index.ts` sits outside the layers, so the root check (`tools/check-structure.sh`) fails it, and a barrel that re-exported `data/` would defeat rule 7. Import a feature's `usecases/` and `domain/` files directly.
- Use `.cjs` (not `.js`) so the config's `module.exports` works even in `"type": "module"` repos.
