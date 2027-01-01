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
The rules that tell keys and passwords in notes are gitleaks': raise their version in
`tools/build-secret-rules.sh`, run it, and commit what it makes.

## Tests

`make test` runs them on Linux, and so does each pull request. A promotion, the pull request into `master`,
also runs the Go tests on plain Windows, with WSL switched off, split over eight machines, which takes about 6
minutes: [.github/workflows/test.yml](.github/workflows/test.yml). A change that breaks only Windows shows there, not
before. A test skipped on Windows says what Windows lacks. Wait for every check before merging.
`tools/testkit/machine` gives a test a home folder and stand-in programs that work on both. A test waits for what has
to come with `machine.Until`, or for a channel up to `machine.Patience`, and not up to a limit of its own: a busy
computer needs many times longer than an idle one. The tests of the Windows window, a module of its own, have their
own limits.

The tests that play a person on qbs's pages run in chrome-headless-shell, and are skipped without one. Point
`QBS_TEST_CHROME` at it. CI installs the version that the workflow names on both systems and sets
`QBS_TEST_NEEDS_CHROME`, so a missing browser fails there.

## Sandboxes

`core/sandboxes/data/maker.go` names the exact versions of microsandbox, Debian and the agents that
sandboxes get. Raise them there: nothing else brings users newer ones. The checksums of microsandbox are
in its release, and `THIRD_PARTY_NOTICES.md` names versions and links that follow them. Then run the test that starts real sandboxes, on Windows or on Linux with KVM. It takes a
few minutes and 3 GB of memory. It also has a worker build an item, looks at the notes and skills a worker has, and talks to a chat, with a stand-in for Claude:

```sh
QBS_TEST_SANDBOXES=1 go test ./core/tests -run TestARealSandbox -v -count=1
```

A new skill goes to workers too, unless it is in `Unfit` in `core/lanes/domain/inside.go` and in
[docs/workers.md](docs/workers.md#what-it-has-to-work-with), with the reason.

`core/forgejo/data/server.go` names the version of Forgejo and the digest of its image. Raise both there, and
qbs [updates what users have](docs/adr/0007-forgejo.md#updating-it). `THIRD_PARTY_NOTICES.md` links that version. The tests of it
download about 190 MB, and take 1 GB of memory and one to two minutes:

```sh
QBS_TEST_SANDBOXES=1 go test ./core/tests -run TestARealForgejo -v -count=1
QBS_TEST_SANDBOXES=1 go test ./cli/tests/cmd/qbs -run 'TestForgejo$' -v -count=1
```

## Betas

A version is tried before it reaches `master`: `next` → `beta` → `master`. `next` takes finished
work all the time. `beta` holds what the next release will be, and stays as it is while people
try it.

1. **Move `beta` to the commit of `next` to try:** `git push origin <commit>:refs/heads/beta`. When
   `beta` has a commit that `next` lacks, merge `next` into it instead. The Beta workflow then
   builds the files of `0.77.0-beta.1`, say, and publishes nothing.
2. **Keep a draft pull request from `beta` to `master` open.** It runs every test, those on Windows
   included, on that commit.
3. **Publish it once both are green:** `tools/publish-beta.sh <file with its notes>`. It is public
   on GitHub from then on, as a pre-release. Neither `qbs update` nor the latest release page offers
   it, so whoever tries it downloads it from its own page. A later beta is installed the same way, and
   `qbs update` goes from a beta to the release after it.
4. **Fix on `next`,** then move `beta` again for the next beta. When `next` has more by now than this
   release should, put only the fix on `beta`, with `git cherry-pick -x`.
5. **Release it:** the `ship-staged` skill's Promote, with `beta` in the place of its staging branch
   and the pull request of step 2, titled `Promote beta to master`, as the one it opens: give it the
   skill's text, and `gh pr ready` before the merge. Afterwards move `beta` to `master`, and bring `next` onto `master` as the skill's Resync staging
   says: release-please leaves out of the changelog what is older than the last release.

## Releases

Release-please runs on pushes to `master`. The empty manifest means there is
no published release yet. With no existing release tag, `initial-version`
sets the first release PR to `0.0.1`. The `simple` strategy writes the plain
`VERSION` file and `CHANGELOG.md` in that PR. The workflow automatically
merges the release PR into `master`, then creates the `v0.0.1` tag and a draft
GitHub release. GoReleaser validates the tagged `VERSION`, builds six CGO-free
binaries and the Windows window for two processors, uploads the binaries'
archives, the installers for Windows and Linux (`qbs-setup_*`,
[ADR 0012](docs/adr/0012-windows-installer.md) and [0013](docs/adr/0013-linux-installer.md)), the window's files, `LICENSE`, the notices and
`SHA256SUMS`, and publishes the draft only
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
