# Install QBS

QBS prepares local AI workspaces and manages a user-wide catalog of curated
skills. Go is only needed to build QBS from source. Project commands
need Git. On a computer without it, Setup in `qbs app` offers to fetch one for qbs alone
([how](docs/adr/0011-git.md)).

## Install on Windows

1. On the [release page](https://github.com/apourman/qbs/releases/latest), download
   `qbs-setup_<version>_windows_amd64.exe`, or `..._arm64.exe` for a computer with an ARM
   processor.
2. Open it. Windows may warn first, see [below](#what-windows-says-about-an-unknown-publisher).
3. Press **Yes** when qbs asks whether to install it. A box shows how far it is.

qbs installs for your Windows user only, with no administrator and no WSL, gets its window and
what its workers need from the same release, adds itself to the Start menu and opens. Its
projects are in the `Projects` folder of your user folder, or where the qbs icon that you had
opened them.

It asks for two things where your computer lacks them:

- **WebView2**, Microsoft's part that the window shows qbs in. Windows 11 and most of Windows 10
  have it. qbs downloads Microsoft's installer from Microsoft only at a yes. After a no, qbs opens
  in your browser.
- **Windows Hypervisor Platform**, which sandboxes need. Switching it on takes an administrator
  and a restart.

[What it puts on Windows](#with-qbs-on-windows) is listed below.

Update from the Setup page, as under [Update](#update).

To remove qbs, open Windows's **Settings**, then **Apps** and **Installed apps**, and uninstall
**qbs**. It first says where your projects and notes are, which stay.

### What Windows says about an unknown publisher

qbs is not signed with a certificate, so Windows cannot say who made it.

- Your browser may say that the file is not commonly downloaded. Choose to keep it: in Edge,
  **...** beside the download, **Keep**, **Show more**, **Keep anyway**.
- On opening it, Windows may show **Windows protected your PC** with **Unknown publisher**.
  Press **More info**, then **Run anyway**. Nothing else is needed, and qbs as installed is not
  asked about again.
- Where Windows's **Smart App Control** is on, there is no **Run anyway**: Windows blocks the
  file. qbs cannot be installed there until it is signed.
- Windows Defender may take an unsigned program for a threat by mistake. Do not add an
  exclusion for it. Report it as a false alarm at
  <https://www.microsoft.com/en-us/wdsi/filesubmission> and to
  [qbs's issues](https://github.com/apourman/qbs/issues).

Before you run it, you can compare the file with the release's `SHA256SUMS`, in PowerShell:
`Get-FileHash .\qbs-setup_<version>_windows_amd64.exe`.

## Install on Linux

1. On the [release page](https://github.com/apourman/qbs/releases/latest), download
   `qbs-setup_<version>_linux_amd64`, or `..._arm64` for a computer with an ARM processor.
2. In a terminal, let it run, and start it:

   ```text
   chmod +x ~/Downloads/qbs-setup_<version>_linux_amd64
   ~/Downloads/qbs-setup_<version>_linux_amd64
   ```

qbs installs for your user only, with no `sudo` and no package manager, adds itself to the menu
of your desktop and opens. Its projects are in `Projects` in your home folder, or where the qbs
icon that you had opened them. Where qbs finds no desktop, it installs and does not open.

Where your computer lacks what sandboxes need, the installation says so with the command that
gives it, as Setup does. Most often it is the right to use KVM:
`sudo usermod -aG kvm "$USER"`, and then sign out and in again.

This is all it puts on the computer (`~/.local/share` is `XDG_DATA_HOME` where that is set):

| Where | What |
| --- | --- |
| `~/.local/bin/qbs` | qbs. |
| `~/.local/share/doc/qbs/` | `LICENSE` and `THIRD_PARTY_NOTICES.md`. |
| `~/.local/share/applications/qbs.desktop` | The entry in the menu. |
| `~/.local/share/icons/hicolor/256x256/apps/qbs.png` | The icon's picture. |

Update from the Setup page, as under [Update](#update).

To remove qbs, run `qbs uninstall`. It stops qbs and removes all of the above and qbs's
settings in `~/.config/qbs`. Your projects, saved notes and what `qbs sync` installed stay, as
do the [versions of your notes](docs/adr/0004-note-versions.md). [Sandboxes](docs/sandboxes.md)
stay too: to delete them, run `qbs sandboxes remove` first. So does what is saved in the
[Forgejo that comes with qbs](docs/forgejo.md). Why the download is not a `.deb`, `.rpm` or
AppImage is in [ADR 0013](docs/adr/0013-linux-installer.md).

## Download a release artifact

Choose the release archive matching the host operating system and CPU. The
local `make release-artifacts` command writes the binaries named below to
`dist/`; published releases package each binary in a `.tar.gz` archive, or a
`.zip` archive on Windows.

| Host | Artifact |
| --- | --- |
| Linux x86-64 | `qbs_<version>_linux_amd64` |
| Linux ARM64 | `qbs_<version>_linux_arm64` |
| macOS Intel | `qbs_<version>_darwin_amd64` |
| macOS Apple Silicon | `qbs_<version>_darwin_arm64` |
| Windows x86-64 | `qbs_<version>_windows_amd64.exe` |
| Windows ARM64 | `qbs_<version>_windows_arm64.exe` |

Verify the download against `SHA256SUMS`, then place the executable on
`PATH`. On macOS and Linux, mark it executable with `chmod +x`. On Linux,
`qbs-setup_..._linux_...` [installs it](#install-on-linux). On Windows,
open `qbs-setup_..._windows_....exe` to
[install it](#install-on-windows), or place the `.exe` in a directory on `PATH`.

Check the installed build with:

```text
qbs --version
```

## Install or update from a release

With Go installed, the simplest global installation is:

```text
go install github.com/apourman/qbs/cli/cmd/qbs@latest
```

Go places the executable in your Go binary directory (`GOBIN`, or otherwise
`GOPATH/bin`). Add that directory to `PATH` if `qbs` is not found. To update an
existing installation, see [Update](#update).

To install a specific release, replace `latest` with its tag. Releases v0.50.0 to
v0.75.0 have `qbs/cmd/qbs` in place of `cli/cmd/qbs`, and older ones `cmd/qbs`.

The installed executable reports the release selected by Go:

```text
qbs --version
```

To build and install QBS into your user-local bin directory on Linux or macOS:

```text
make install PREFIX="$HOME/.local"
export PATH="$HOME/.local/bin:$PATH"
```

For a system-wide install, use `PREFIX=/usr/local` with the permissions
required by your system.

To update the local installation from a checkout of the default branch
(`master`):

```text
make update-local
```

This rebuilds QBS into `~/.local/bin/qbs` and synchronizes the global curated
skill catalog. To run that update automatically after commits on the default
branch, opt in once with:

```text
make enable-local-updates
```

The hook is local to this Git checkout. It never prevents a commit from
completing; if an update fails, it prints a warning and can be rerun manually.
The update targets the branch `origin/HEAD` names, or `master` when it is
unset; set `QBS_UPDATE_BRANCH` to watch a different branch. After pulling a
change to `tools/post-commit-local`, rerun `make enable-local-updates` to
refresh the installed hook.

## Update

One command updates everything that you installed:

```text
qbs update
```

It prints a line for each part:

| Part | What the update does |
| --- | --- |
| qbs itself | Installs the newest release over itself, once it matches the release's checksum and starts. |
| The Windows window, on Windows and in WSL | Replaces an older one with that release's, checked the same way, also while it is open. The icon goes on opening the same folder. A newer window stays. |
| Skills, agents and shared instructions | Installs that release's. A skill you changed is kept and named. |

A part you never installed stays out. When a part fails, its line says why, the others are
updated all the same, and the command fails: run `qbs update` again to finish. Then click
the qbs icon, or start `qbs app` in its terminal again, to see the new version's page.

Without a terminal, press **Check for updates** in Setup in `qbs app`, and then **Update**. That
[does the same](cli/README.md#the-update-button) for the release that the page shows, and then brings
you back to the same page on the new version. qbs asks GitHub for the latest release only when you
check or run `qbs update`, never by itself.

While a worker or a chat is at work, both ways ask before they go on: the page offers **Update
now** and **Not now**, and `qbs update` asks `[y/N]`, where no answer is a no. The new qbs takes
over by interrupting them. Their work is saved, which can take a few minutes, and **Carry on** has
them go on.

Where qbs may not write to its own folder, run `sudo qbs update` first and then
`qbs update`. [What `qbs update` does](cli/README.md#what-qbs-update-does) has the details,
and how to install a certain version.

An update that is cut off, as when the computer is switched off, leaves a qbs that starts, the
older or the newer one. Update again to finish it.

Windows Defender may take a new qbs [for a virus by mistake](#what-windows-says-about-an-unknown-publisher),
and refuse or remove it. The update then says so and leaves you with the earlier version, or puts that one
back. Try again later, and do not add an exclusion.

On Windows, both ways work while qbs and its window are open. A window that is open goes on as
it is, and the next one is new. Windows keeps the file of a program that runs, so the earlier one
stays beside the new one, as `qbs-<number>.old`, until qbs starts again. A download that was cut
off is `qbs-<number>.new.exe`, and goes at a start at least a minute later. Where qbs may not write to its own folder, such as in
`Program Files`, open the terminal as administrator. A qbs from before it could update itself on
Windows is updated once by hand: run `qbs app --icon` again from the new download.

## The icon on Windows

One command puts the qbs icon in the Start menu, for qbs on Windows itself or in WSL. It
downloads the [Windows window](app/windows/README.md) of the release you run, checks it
against the release's `SHA256SUMS`, and installs it for your Windows user only. A click
opens your projects in that window, or brings it to the front.

The icon opens a browser window instead, and the command says why, when the window
cannot be installed: offline, with a qbs that is not from a release, or with one from before
releases held the window. When the download does not match its checksum, nothing changes.

### With qbs on Windows

Unpack the release's `.zip`, and run this in PowerShell in that folder:

```powershell
.\qbs.exe app --icon C:\path\to\your\projects
```

It installs qbs too, with no administrator and no WSL. In a new terminal, `qbs` runs it, and
`qbs app --window` opens the same window as the icon. Where the icon opens a qbs in WSL, the
command asks whether it should open this one instead, and leaves it unless you answer `y`.
`qbs app --icon` run in WSL later asks the same way before it takes the icon back.

Where the icon opens a browser window, qbs's own terminal window stays minimised in the
taskbar, and closing it stops qbs.

This is all it puts on Windows:

| Where | What |
| --- | --- |
| `%LOCALAPPDATA%\Programs\qbs\` | qbs, the window, the icon's picture, `LICENSE` and `THIRD_PARTY_NOTICES.md`, and `qbs-linux-<version>`, the qbs that workers run in their sandboxes. |
| `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\qbs` | The entry in Windows's list of installed apps. |
| `Path` in `HKCU\Environment` | That folder, added to your `PATH`. |
| `%LOCALAPPDATA%\qbs\webview\` | What the window's browser, WebView2, keeps. |
| `%APPDATA%\Microsoft\Windows\Start Menu\Programs\qbs.lnk` | The icon. |

To take it away, save the notes you are writing, and uninstall **qbs** in Windows's list of
installed apps, or run `qbs uninstall`. It closes qbs and
its window, and removes all of the above and qbs's settings in `%USERPROFILE%\.config\qbs`,
so text not yet saved in the window is lost. Your projects, saved notes and what `qbs sync`
installed stay, as do the [versions of your notes](docs/adr/0004-note-versions.md) in
`%USERPROFILE%\.local\share\qbs\versions`, and so do the icon and `webview` of a qbs in WSL.
[Sandboxes](docs/sandboxes.md) stay too: to delete them, run `qbs sandboxes remove` first. So does
what is saved in the [Forgejo that comes with qbs](docs/forgejo.md).

### With qbs in WSL

Run this in WSL:

```text
qbs app --icon /path/to/your/projects
```

Where the icon opens a qbs on Windows itself, the command asks whether it should open this one
instead, and leaves it unless you answer `y`. It installs the window either way, so that
`qbs app --window` in WSL opens it.

[`qbs update`](#update) replaces the window from then on; an older one goes on working until
then, and says so when it cannot.

This is all it puts on Windows:

| Where | What |
| --- | --- |
| `%LOCALAPPDATA%\qbs\qbs-window.exe` | The window. |
| `%LOCALAPPDATA%\qbs\qbs-window.version` | Which release the window came from, so that the app can say when it is older than qbs. |
| `%LOCALAPPDATA%\qbs\qbs-window-*.old` | An earlier window that was open when it was replaced. It is deleted the next time qbs puts a window there. |
| `%LOCALAPPDATA%\qbs\THIRD_PARTY_NOTICES.md` | The licences of what the window is built from. |
| `%LOCALAPPDATA%\qbs\qbs.ico` | The icon's picture. |
| `%LOCALAPPDATA%\qbs\webview\` | What the window's browser, WebView2, keeps. |
| `%APPDATA%\Microsoft\Windows\Start Menu\Programs\qbs.lnk` | The icon. |

To remove it, close the window and run this in PowerShell. qbs in WSL and your projects stay
as they are:

```powershell
Remove-Item -Recurse "$env:LOCALAPPDATA\qbs"
Remove-Item "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\qbs.lnk"
```

## Project initialization

Initialize the current repository with specifications, research storage,
engineering guidance, and shared Git excludes. Shared agent instructions are
installed globally by `qbs sync`, not per repository:

```text
qbs init
```

Initialization creates `.research/` for local research, `.specs/` for local
specifications, and `.artifacts/` for local HTML pages. It does not create or modify harness-native agent or skill
directories in the project. Curated skills are managed only through the global
skill catalog and global harness targets described below. The repository-root
`context.md` file is also added to the repository-local Git common exclude, so
domain context stays local and is not tracked accidentally. For a project whose
[notes are in the notes folder](cli/README.md#where-the-notes-are), the note folders
are made there instead.

Initialization also creates local engineering guidance in `docs/agents/`,
including the issue-tracker and domain-documentation configuration. Local
Markdown records under `.specs/` remain authoritative regardless of configured
repository remotes. Triage status, notes, decisions, and agent briefs stay in
those local issue records. `qbs init` and ordinary local triage do not create
or update hosted issues, labels, or comments.

Hosted projection is a separate future interface, not part of initialization
or local triage. If projection support is added, it must require an explicit
request and use the authoritative local record as its input. Existing local
files are preserved, and `docs/agents/` is excluded through the
repository-local Git common exclude file. When `docs` is a symbolic link to a
folder inside the repository, each guide is also excluded where the link leads.
When `docs` is, or leads into, a submodule or another repository inside this one,
and that repository's Git directory lies inside this one, the guides are excluded
in its exclude file too, and `qbs init` stops if it tracks one of them.

## Global curated skills

Import either one skill directory containing `SKILL.md`, or a collection whose
immediate child directories each contain `SKILL.md`:

```text
qbs skills import /path/to/skill
qbs skills import /path/to/collection
```

The canonical catalog lives at `~/.qbs/skills/`. By default, imports are
synchronized to Codex's shared global agent skill directory, `~/.agents/skills/`,
as well as Claude's `~/.claude/skills/` and OpenCode's
`~/.config/opencode/skills/`. QBS marks its synchronized copies and refuses to
replace an unmanaged skill with the same name. Use `--force` only to replace an
existing catalog entry; it does not override unmanaged destinations.

```text
qbs skills list
qbs skills sync
qbs skills remove <name>
qbs sync
```

Each QBS release bundles the skills tracked in the repository. `qbs sync` and
`qbs skills sync` refresh those skills in the canonical catalog before syncing
all catalog entries to the configured global targets. Other imported skills
remain in the catalog and take precedence when their names match bundled
skills, except an unchanged copy of a bundled skill imported before v0.12.0,
which counts as bundled. Both ask before they replace
[a skill you changed](cli/README.md#a-skill-you-changed). `qbs sync` also generates QBS's built-in agents for all
supported harnesses. Agent files are installed globally under
`~/.codex/agents/`, `~/.claude/agents/`, and
`~/.config/opencode/agents/`. QBS refreshes files marked as generated by QBS,
deletes the ones it generated for agents it no longer ships, and preserves
unmanaged agent files with conflicting names. An edit to a file that QBS
generated is replaced without a question, or deleted with its agent. To keep a
changed agent, save it as your own under another name: the file's, and the
`name` inside it where it has one. QBS leaves it alone, and its skills go on
calling the original.

Set `QBS_HOME` to relocate the catalog. Set `QBS_SKILL_TARGETS` to an
OS-path-list of global directories when harness discovery paths differ from the
defaults. Curated skills remain global. Existing project-only skills may still
live in project-local harness directories, but `qbs init` does not create or
modify them.

## Build release artifacts locally

The project uses Conventional Commits and release-please for published
releases. Merges to `master` are analyzed to maintain a release PR, which is
automatically merged into `master` after updating `VERSION` and
`CHANGELOG.md`. The follow-up workflow creates a `v<version>` tag with a draft
release. GoReleaser then builds the tagged binaries for Linux, macOS, and
Windows on amd64 and arm64, and the [Windows window](app/windows/README.md) as a
file of its own for each of the two, and publishes the release after uploading
them.

For local packaging, from a checkout with Go installed, run:

```text
make release-artifacts
```

This produces standalone, CGO-free binaries for Linux, macOS, and Windows,
plus `dist/SHA256SUMS`. The version is embedded in each binary and is shown by
`qbs --version`. Run `make smoke-release` to build the artifacts and exercise
initialization and skill synchronization from a fresh temporary environment.
