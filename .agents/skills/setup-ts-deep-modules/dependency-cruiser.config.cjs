// @ts-check
// Layer guard for one TypeScript package, from the project-structure standard.
//
// Paths are relative to the FEATURE ROOT, the directory that holds the
// features: the package directory. Run depcruise from there. Each top-level
// directory is a feature (or `shared/`), and each feature holds four layers.
// A feature is a DEEP MODULE: its public surface, to other features'
// `presentation/` only, is `usecases/` and `domain/`; its `data/` and
// `presentation/` are private to it. Files at the
// feature root (`main.ts`, the composition root) match none of the layer
// rules, so they may wire every layer together.
//
// Only a named exception for an existing crossing, or a `pathNot` for the
// integration layer the project-structure ADR names, ever edits this file. It
// matches layer directories, which the project-structure standard requires.

/** `<feature>/<layer>/` for any of the named layers. */
const layer = (names) => `^[^/]+/(${names})/`;
const packages = ["npm", "npm-dev", "npm-optional", "npm-peer", "npm-no-pkg", "npm-unknown"];

/** @type {import('dependency-cruiser').IConfiguration} */
module.exports = {
  forbidden: [
    {
      name: "domain-imports-only-domain",
      comment: "domain/ imports no other layer.",
      severity: "error",
      from: { path: layer("domain") },
      to: { path: layer("usecases|data|presentation") },
    },
    {
      name: "domain-uses-only-the-standard-library",
      comment: "domain/ imports no third-party package.",
      severity: "error",
      from: { path: layer("domain") },
      to: { dependencyTypes: packages },
    },
    {
      name: "usecases-reach-data-through-domain",
      comment: "usecases/ reaches stored data only through the interfaces in domain/.",
      severity: "error",
      from: { path: layer("usecases") },
      to: { path: layer("data|presentation") },
    },
    {
      name: "data-implements-domain",
      comment: "data/ implements the domain interfaces and imports no layer above it.",
      severity: "error",
      from: { path: layer("data") },
      to: { path: layer("usecases|presentation") },
    },
    {
      name: "presentation-calls-usecases",
      comment: "presentation/ calls usecases/, even a pass-through, never data/.",
      severity: "error",
      from: { path: layer("presentation") },
      to: { path: layer("data") },
    },
    {
      name: "only-presentation-crosses-features",
      comment:
        "A feature's domain/, usecases/ and data/ import no other feature, so a use case never calls another use case. shared/ is open to every feature, as far as the layer rules above allow.",
      severity: "error",
      from: { path: "^([^/]+)/(domain|usecases|data)/" },
      to: { path: layer("domain|usecases|data|presentation"), pathNot: "^($1|shared)/" },
    },
    {
      name: "presentation-meets-features-at-usecases-and-domain",
      comment:
        "presentation/ reaches another feature only through its usecases/ and domain/, never its data/ or presentation/.",
      severity: "error",
      from: { path: "^([^/]+)/" },
      to: { path: layer("data|presentation"), pathNot: "^($1|shared)/" },
    },
    {
      name: "shared-uses-no-feature",
      comment: "shared/ never imports a feature.",
      severity: "error",
      from: { path: "^shared/" },
      to: { path: layer("domain|usecases|data|presentation"), pathNot: "^shared/" },
    },
    {
      name: "no-circular",
      comment: "No dependency cycles.",
      severity: "error",
      from: {},
      to: { circular: true },
    },
  ],
  options: {
    doNotFollow: { path: "node_modules" },
    // Type-only imports count too: `import type` from data/ is still a dependency.
    tsPreCompilationDeps: true,
    tsConfig: { fileName: "tsconfig.json" },
    enhancedResolveOptions: {
      extensions: [".ts", ".tsx", ".js", ".jsx", ".json"],
    },
  },
};
