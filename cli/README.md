# The qbs command

The commands of `qbs`, and the program itself: `cmd/qbs/` builds it, wires it together and
routes each command to its feature. A command reads its arguments, calls the
[core](../core/README.md) and prints. For `qbs app` and `qbs backlog` it also picks the port
and prints the address, and the [page](../app/README.md) answers there. It needs Go and Git to
build.

```mermaid
flowchart LR
    T[Terminal] --> C[cli]
    C -->|use cases| K[core]
    C -->|what it listens on| A[app]
```

It is one of three packages of a Go module whose `go.mod` is at the repository root. The layer
rules are in [docs/adr/0001-project-structure.md](../docs/adr/0001-project-structure.md).

## Install

```sh
go install github.com/apourman/qbs/cli/cmd/qbs@latest
```

## Where the notes are

`qbs notes` prints the folder that this project's notes are in, and `qbs notes specs` that of one
kind: `backlog`, `specs`, `research`, `artifacts` or `memory`, which is what Claude remembers.

```console
$ qbs notes specs
/home/sam/qbs-notes/recipe-box/specs
```

- It prints one whole path. Ask for each kind by name instead of adding it to
  the first, since beside the code the names start with a dot.
- It works in any folder of the project. A linked worktree gets its primary checkout's notes.
- A kind the project does not have yet gets the path where it belongs, so make the folder before
  you write there.
- Without notes, or outside a Git repository, it says so in one sentence and fails.

In the notes folder, a project has a folder with its name and a card, `project.md`:

```yaml
code: "~/repos/recipe-box"
notes: here
```

qbs looks in this order:

1. The card's folder, when `code` is the project's own folder and `notes` is `here`. New project,
   [moving the notes](../docs/moving-notes.md) and [`qbs bring`](../docs/bringing-in.md) write it.
   Folders beside the code then do not count.
2. Beside the code, as folders or links. Projects from before that are there.
3. The card's folder without that line, unless `code` names another project's folder.
4. Without any of these, the folder that had them when qbs last
   [kept versions](../docs/adr/0004-note-versions.md) of them, as after the project was renamed
   or its folder in the notes folder was deleted.

[Moving a project's notes](../docs/moving-notes.md) there is `qbs notes move`, and
[Claude's memories](../docs/claude-memories.md) `qbs notes move memory`.

## A skill you changed

It is yours. qbs keeps a fingerprint in each copy it installs, so it can tell a changed
copy from an old one. `qbs sync` and `qbs skills sync` ask before they replace a changed one,
in a tool's folder or in the catalog:

- **No**, or nobody there to answer, keeps your copy and counts it as skipped. A built-in
  skill you changed in the catalog is then what the tools get.
- **Yes** replaces it.

`qbs skills remove`, or a release that no longer ships the skill, leaves the copies you changed
in the tools' folders. Such a release also leaves the one you changed in the catalog, while
`qbs skills remove` deletes it there. `qbs skills import --force` replaces every copy of the
skills it imports, changed or not, without asking.

A copy installed before qbs kept fingerprints counts as changed when it differs from the
catalog's. In the catalog itself it counts as unchanged.

## What `qbs update` does

1. It installs the latest release over itself, or the one you name, once that matches the
   release's checksum and starts. If either fails, everything stays as it was. The new one is started
   once more in its place, and when it does not start there, the earlier one is put back. When you
   have the latest already, it is not downloaded again.
2. The new qbs then updates the Windows window, the skills, the agents and the shared
   instructions, with a line for each. What you never installed stays out.
   - On Windows and in WSL, an older window is replaced, also while it is open, once the download matches the
     release's checksum. The icon stays as it is, and a newer window is left alone. In WSL, when
     Windows does not answer, the window gets no line.
   - [A skill you changed](#a-skill-you-changed) is kept and named; `qbs sync` asks before it
     replaces it.

When a part fails, its line says why, the others are updated all the same, and the command fails.
Run `qbs update` again to finish, also after one that was [cut off](../INSTALL.md#update).

After `qbs update <version>` to a version from before this, it names the commands for the other
parts: `qbs sync`, and `qbs app --icon <folder>` for the window, with the folder your icon opens,
since that sets the icon too.

With `sudo`, it replaces only qbs, since the rest is yours and not root's. Run `qbs update` again
without it. When you named a version, run `qbs sync` instead, and for a Windows window the
`qbs app --icon <folder>` that it names. The app says when a part is
[older than qbs](../app/README.md#the-version), and
[contracts/finish-update.md](../contracts/finish-update.md) how the old qbs starts the new one.

## The Update button

**Update** in Setup in `qbs app` does what `qbs update` does, for the release that the page shows, and no other.
When only the window or the skills are older, qbs itself is neither downloaded nor replaced.

- It waits its turn behind whatever else changes something, such as a project being made.
- It goes on when the page is closed, and each page of this qbs shows how far it is, or how the last
  one ended. Pressing twice, also in two windows, starts one update. A click on the icon meanwhile
  shows that page and starts no other qbs. A qbs told to stop ends the update first.
- When every part is done and a page shows it, qbs finishes what else it was asked, and the new one
  takes its place at the same address. The page comes back where you are,
  and says so once. With no page open, the next click on the icon starts the new one.
  Other tabs and windows may have to be opened again.
  With only the window or the skills older, nothing restarts.
- When a part failed, the page shows each part's line. Another press finishes it, and **Go on to**
  the new version restarts without it.
- When the new qbs does not answer within 30 seconds, the page says how to start it: a click on the
  icon, or a new start in the terminal. [contracts/restart.md](../contracts/restart.md) has the rest.
- Where qbs may not write to its own folder, the page shows `sudo qbs update` in place of the
  button, and on Windows itself a link to the release.

## What `qbs usage` counts

It shows the tokens Claude Code and Codex used in the last 7 days, or `--days N`, by
project, agent and model, the most first. A worktree counts towards its project. It
reads the logs both keep on this computer, below `~/.claude/projects/` and
`~/.codex/sessions/`, or below `CLAUDE_CONFIG_DIR` and `CODEX_HOME`, and takes only
folders, models and token counts out of them.

Chats, sessions run on the Windows side and Codex sessions you archived are not
counted. Claude Code deletes old logs by itself, so a long period may show less than
was used.

## Build

```sh
make build   # writes bin/qbs from ./cli/cmd/qbs
```

## Tests

```sh
make test
```

Tests that play a person in the browser need `chrome-headless-shell`, and the one
that makes a project on a real Forgejo needs `podman` and Forgejo's image. Each is
skipped where those are missing. To get the image:

```sh
podman pull data.forgejo.org/forgejo/forgejo:17-rootless
```

`tests/cmd/qbs/` holds those that build the real program and run it, with its page.
