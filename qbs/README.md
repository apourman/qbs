# qbs

The QBS command-line program: a calm, local-first foundation for AI-assisted
workspaces. It is a package inside the repository's Go module (`go.mod` stays
at the repository root) and needs Go and Git to build.

```mermaid
flowchart LR
    Q[qbs] <-->|work and notes| P[Project folders and notes folder]
    L[Claude Code and Codex logs] -->|token counts| Q
    Q -->|pages on this computer only| B[Browser]
    Q -->|new repository and first commit| F[Forgejo]
    Q -->|new repository with its first commit, or a deploy key for the copy| G[GitHub]
    F -->|keeps the copy| G
```

Its features sit directly in this directory: `workspace/`, `skills/`,
`agents/`, `backlog/`, `overview/` (every project on one page, for `qbs app`),
`projects/` (making a new project, and the setup it needs), `leftovers/`,
`usage/` (the tokens each project used, for `qbs usage`) and `selfupdate/`, beside
`shared/`, which holds what the two web pages have in common, how a printed name is kept
from steering the terminal, how features start Git, the limit on reading a project's
files, and how a file of a qbs release is downloaded and checked, and `workflows/`,
which runs several features in order to make a project. Each holds `domain/`, `usecases/`, `data/` and
`presentation/`, leaving out a layer with no code. `cmd/qbs/` is the composition
root and routes each command to its feature. Tests are in `tests/`, at the path
of the code they test, apart from two in `cmd/qbs/` that need what only it has.
The layer rules, and those two tests, are in
[docs/adr/0001-project-structure.md](../docs/adr/0001-project-structure.md).

## Who can use the page

`qbs app` lets in only the browser it opened, until it stops. It opens one with a ticket
that works once, signed with a key in `~/.config/qbs/app-key` that only the user can
read; a cookie does the rest. On Linux and WSL it also hangs up on programs of other
users. With WSL's `networkingMode=mirrored`, what connects from Windows belongs to no program
in Linux; `qbs app` lets it try, but not while another Linux user has a connection to its port.
In WSL's `consomme` mode, called `virtioproxy` before WSL 2.9, `qbs app` hangs up on browsers
in Windows and its window stays empty; it says so in the terminal when it starts, and in a
message box when started from the icon (run `qbs app --icon` again for an icon made before
this). WSL can fall back to that mode by itself: if `wslinfo --networking-mode` prints either
name, set `networkingMode=mirrored` in `.wslconfig`, which needs Windows 11 22H2 or later, and
restart WSL.
Addresses under `/open/` open one folder of a project's files, for artifact pages.

`qbs backlog` opens the project's board in the `qbs app` of the folder around it. It uses one
that runs already, unless that is older than itself; then it starts another beside it.

The pages show only what is in a project's own folders: a link in them that leads elsewhere
does not open. `.backlog` or `.specs` may itself be a link, as to a notes vault. An item or
note over 4 MB, and what comes after the first 64 MB of a project's items or of its notes,
is left out, and the page names it. Of an HTML page only the start is read, whatever its size.

Each `qbs app` records its port in `~/.config/qbs/apps/`, in a file for its folder, so that
the icon opens the one that runs already. A record counts only when what answers there proves
that it has the same key and shows the same folder. Closing a window leaves `qbs app` running.

## Removing a project

**Remove from qbs**, at the end of a project's page, only takes it off the list, by a file in
`~/.config/qbs/removed/`. **Removed projects** on Home brings it back, as New project with its
name does. `qbs backlog` still opens its board.

## A page for another program

A program on this computer that shows the page itself asks for it with
`qbs app --address <folder>`, as [contracts/app-address.md](../contracts/app-address.md) describes.

In WSL, `qbs app --icon` installs such a program, [`window/`](../window/README.md), from the
release of its own version. On Windows that is the folder `%LOCALAPPDATA%\qbs` and the entry `qbs`
in the Start menu; delete both to remove it. [INSTALL.md](../INSTALL.md#the-icon-on-windows) lists
each file.

## What `qbs usage` counts

It shows the tokens Claude Code and Codex used in the last 7 days, or `--days N`, by
project, agent and model, the most first. A worktree counts towards its project. It
reads the logs both keep on this computer, below `~/.claude/projects/` and
`~/.codex/sessions/`, or below `CLAUDE_CONFIG_DIR` and `CODEX_HOME`, and takes only
folders, models and token counts out of them.

Chats, sessions run on the Windows side and Codex sessions you archived are not
counted. Claude Code deletes old logs by itself, so a long period may show less than
was used.

## What a new project uses

The Setup page of `qbs app` shows which of these are there, and changes them.

| Setting | What it is for |
| --- | --- |
| Where code should live, in `~/.config/qbs/settings.json` | What New project starts from: on GitHub, on your own Forgejo, or only on this computer. One project can differ. |
| The notes folder, in the same file: `~/qbs-notes/` until you choose, or `~/vault/` if you have one | The project's notes, linked from its code folder. |
| Git's `user.name` and `user.email` | Any project: Git writes them on its first commit. One that Git sets for the code folder alone, with `includeIf "gitdir:..."`, counts too, and Setup leaves it as it is. |
| Git's global `forgejo.url` and a token in `~/.config/qbs/forgejo-token` | A private Forgejo repository. The token needs `chmod 600` and may read and write repositories and the user. The address must use `https` unless it is on this computer. qbs takes `localhost` to be `127.0.0.1` only. Setup finds a Forgejo at `http://localhost:3000` by itself, opens its token page filled in (Forgejo 15 or newer), and saves nothing until Forgejo says who the user is. Disconnecting deletes the token and keeps the address. |
| `gh`, signed in | A private GitHub repository, or a private copy of the one on Forgejo, which Forgejo keeps up to date. For its own repository, the project's Git settings also let Git sign in through `gh`. Setup starts `gh auth login` for whoever is not signed in and shows its code. That sign-in also asks for the `workflow` right, which pushing GitHub Actions files needs. If you signed in to `gh` without qbs, `gh auth refresh --hostname github.com --scopes workflow` adds it. Without `gh` it shows the command that installs it, or a link to GitHub's instructions. Disconnecting leaves `gh` signed in and sets `noGitHub` in `~/.config/qbs/settings.json`. |

## Backups of notes

qbs backs nothing up. A backup of your own can say how it went in `Saving status.md`, in
the folder it saves: `**No problems.**`, or `**Needs attention.**` and what is wrong on the
same line. `qbs app` reads that file in the notes folder, in the folders you moved from and
in `~/vault/` and `~/qbs-notes/`, and shows a problem, or a report more than 7 days old.
While the notes folder has none, New project marks the project's card `save-online: false`
and `save-online-asked: false`.

## Install

```sh
go install github.com/apourman/qbs/qbs/cmd/qbs@latest
```

## Build

```sh
make build   # writes bin/qbs from ./qbs/cmd/qbs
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
