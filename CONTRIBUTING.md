# Contributing

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org/), for example
`fix: handle missing skill metadata` or `feat: add skill search`. Release-
please uses commit types to prepare the release PR and changelog.

Breaking changes before version 1.0 increase the minor version: use a
`BREAKING CHANGE:` footer (or `!` in the commit subject) and release-please
will produce `0.x.0`. After 1.0, breaking changes use the usual major bump.

## Building

`make build` needs only Go. The editor of the notes pages is a bundle that is committed; whoever
changes `tools/editor/` runs `tools/build-editor.sh`, which needs Node, and commits what it makes.

## Tests

`make test` runs them on Linux. Each pull request, and each push to `next` or `master`, also runs the Go tests on
plain Windows: [.github/workflows/test.yml](.github/workflows/test.yml). A test skipped there says what Windows
lacks. Wait for both before merging. A test that needs a home folder or a stand-in program gets them from
`tools/testkit/machine`, which makes them work on both.

## Releases

Release-please runs on pushes to `master`. The empty manifest means there is
no published release yet. With no existing release tag, `initial-version`
sets the first release PR to `0.0.1`. The `simple` strategy writes the plain
`VERSION` file and `CHANGELOG.md` in that PR. The workflow automatically
merges the release PR into `master`, then creates the `v0.0.1` tag and a draft
GitHub release. GoReleaser validates the tagged `VERSION`, builds six CGO-free
binaries and the Windows window for two processors, uploads the binaries'
archives, the window's files and `SHA256SUMS`, and publishes the draft only
after successful uploads. A build or validation failure leaves the release as
a draft for investigation.

Each release that a promotion makes begins with "What's new": up to three plain
sentences for people who use qbs, then the patch notes, above the list of
commits. [contracts/release-notes.md](contracts/release-notes.md) describes that
part. The `ship-staged` skill's Promote writes it, shows it before the merge into
`master`, since it will be public, and adds it once the release is published.

After `v0.0.1` is published, a `fix:` commit produces `0.0.2`; a `feat:`
commit produces `0.1.0`. Before 1.0, a breaking commit increases the minor
version (for example, `0.1.0` to `0.2.0`). Do not manually increment
`VERSION` or use `tools/release.sh` for published releases. That script is
deprecated; `tools/build-release.sh` remains available for local artifact
and smoke-test builds.
