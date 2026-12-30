# The qbs app

What opens from the icon of qbs: the page, with Home, New project, Setup and each project's
board and [notes](../docs/adr/0003-notes-editor.md), in a browser on this computer only. The
page is a library, which [`qbs`](../cli/README.md) serves for `qbs app` and `qbs backlog`. On
Windows its own program shows it in one window.

```mermaid
flowchart LR
    W[windows] -->|shows| P[The page]
    B[Browser] -->|with a ticket| P
    P -->|use cases| K[core]
```

## Who can use the page

`qbs app` lets in only the browser it opened, until it stops or an update restarts it. It opens one with a ticket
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
does not open. A project's note folders may be links, or
[in the notes folder](../cli/README.md#where-the-notes-are). An item or note over 4 MB, and what
comes after the first 64 MB of a project's items or of its notes, is left out, and the page
names it. Of an HTML page only the start is read, whatever its size.

Each `qbs app` records its port in `~/.config/qbs/apps/`, in a file for its folder, so that
the icon opens the one that runs already. A record counts only when what answers there proves
that it has the same key and shows the same folder. Closing a window leaves `qbs app` running.

## Removing a project

**Remove from qbs**, at the end of a project's page, only takes it off the list, by a file in
`~/.config/qbs/removed/`. **Removed projects** on Home brings it back, as New project with its
name does. `qbs backlog` still opens its board.

## The version

The line above Setup names the qbs that runs, and opens **Version and updates** in Setup. When
the program file changed since the start, as after `qbs update`, the page asks that file for its
version and says how to finish. It looks again whenever you come back to the page, which asks
nothing of the internet.

Only a click on **Check for updates** there asks GitHub for the latest release, with nothing in
the request about you or your projects. The answer stays in `~/.config/qbs/update-check.json`.

In WSL, the [Windows window](windows/README.md) has a row there too. qbs writes down beside it
which release it came from. While that is older than qbs, or was never written, the line says
"Update unfinished".

The **Skills** row stands for all that `qbs sync` installs: skills, agents and shared
instructions. It says "Older than qbs", and the line "Update unfinished", when `qbs sync` would
change any without a question. [A skill you changed](../cli/README.md#a-skill-you-changed)
is named there and gives no warning; one that you imported or put there yourself is not compared.
While an update of qbs itself waits, skills that differ get no row, since they may be the newer ones.

A qbs built from source compares no window, names `qbs sync` for the skills, and only says which
release is the latest. Others get an [Update button](../cli/README.md#the-update-button) when
there is something to update.

## A page for another program

A program on this computer that shows the page itself asks for it with
`qbs app --address <folder>`, as [contracts/app-address.md](../contracts/app-address.md) describes.

In WSL, `qbs app --icon` installs such a program, [`windows/`](windows/README.md), from the
release of its own version. [INSTALL.md](../INSTALL.md#the-icon-on-windows) lists what it puts on
Windows, and how to remove it.

## What a new project uses

The Setup page of `qbs app` shows which of these are there, and changes them.

| Setting | What it is for |
| --- | --- |
| Where code should live, in `~/.config/qbs/settings.json` | What New project starts from: on GitHub, on your own Forgejo, or only on this computer. One project can differ. |
| The notes folder, in the same file: `~/qbs-notes/` until you choose, or `~/vault/` if you have one | The project's notes, in a folder with its name. Its code folder gets none, and no links. |
| Git's `user.name` and `user.email` | Any project: Git writes them on its first commit. One that Git sets for the code folder alone, with `includeIf "gitdir:..."`, counts too, and Setup leaves it as it is. |
| Git's global `forgejo.url` and a token in `~/.config/qbs/forgejo-token` | A private Forgejo repository. The token needs `chmod 600` and may read and write repositories and the user. The address must use `https` unless it is on this computer. qbs takes `localhost` to be `127.0.0.1` only. Setup finds a Forgejo at `http://localhost:3000` by itself, opens its token page filled in (Forgejo 15 or newer), and saves nothing until Forgejo says who the user is. Disconnecting deletes the token and keeps the address. |
| `gh`, signed in | A private GitHub repository, or a private copy of the one on Forgejo, which Forgejo keeps up to date. For its own repository, the project's Git settings also let Git sign in through `gh`. Setup starts `gh auth login` for whoever is not signed in and shows its code. That sign-in also asks for the `workflow` right, which pushing GitHub Actions files needs. If you signed in to `gh` without qbs, `gh auth refresh --hostname github.com --scopes workflow` adds it. Without `gh` it shows the command that installs it, or a link to GitHub's instructions. Disconnecting leaves `gh` signed in and sets `noGitHub` in `~/.config/qbs/settings.json`. |

## Versions of notes

While `qbs app` runs, it keeps [versions](../docs/adr/0004-note-versions.md) of every project's
notes on this computer, whoever changes them. **Versions** on a note's page shows what changed and
brings one back. **Deleted**, among a project's notes, has those that are gone, and names the files
that are too big for versions. It needs Git.

## Backups of notes

qbs backs nothing up off this computer. A backup of your own can say how it went in `Saving status.md`, in
the folder it saves: `**No problems.**`, or `**Needs attention.**` and what is wrong on the
same line. `qbs app` reads that file in the notes folder, in the folders you moved from and
in `~/vault/` and `~/qbs-notes/`, and shows a problem, or a report more than 7 days old.
While the notes folder has none, New project marks the project's card `save-online: false`
and `save-online-asked: false`.

## Modules

| Module | For |
| --- | --- |
| [`windows/`](windows/README.md) | Shows the page in its own window on Windows. |

## Tests

`make test` at the repository root runs them. Those of the page in the real program are in
[`cli/`](../cli/README.md#tests).
