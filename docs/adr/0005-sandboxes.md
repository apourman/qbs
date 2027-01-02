# Sandboxes

Agents work in sandboxes: small Linux virtual machines on the user's own computer, on Windows
and on Linux. [microsandbox](https://github.com/superradcompany/microsandbox) makes them.

## Why microsandbox

- It runs on Windows without WSL, and on Linux, needs no account or server, and is open source
  (Apache 2.0). Docker's sandboxes need an account and are not.
- Each sandbox has a kernel of its own, so an agent can be its administrator without being
  anything on the computer.
- **Through its command, `msb`, not its Go library,** which needs a C compiler for every build
  of qbs and one for each system. The command says all that qbs needs as JSON.
- Its makers call it beta, and its Windows support a preview. So one place knows it, below.

## Who does what

| Part | What it does |
| --- | --- |
| `Sandboxes` in `shared/domain/` | The interface for whoever uses sandboxes: start, resume, stop, remove, resize, list, and run a command with its input and output connected. |
| `shared/data/microsandbox.go` | Implements it with `msb`. |
| `shared/data/counted.go` | Wraps it, whoever makes the sandboxes: starts and grows only what the computer has memory for. `shared/data/closed.go` has it refuse folders that no sandbox may see, below. `cli/cmd/qbs/sandboxes.go` wires it, and gives whatever starts sandboxes this one, and one alone in a program, so that two starts at once are counted in turn. |
| `sandboxes/` | What the user does with them: seeing what the computer lacks, making them ready, choosing what each gets, removing everything. Its interface `Maker` is implemented by `sandboxes/data/`. |

Another maker of sandboxes replaces `microsandbox.go` and `sandboxes/data/`, and nothing else.
The interface is in `shared/` because lanes and the Forgejo that comes with qbs both start
sandboxes, and features do not call each other.

## What a computer gets

Everything is below `~/.qbs/sandboxes`, and removing sandboxes deletes that folder. qbs neither
uses nor changes another microsandbox of the user's: it sets `MSB_HOME` and drops every other
`MSB_` setting.

1. **The program.** One exact release from GitHub, compared with the checksum that is in qbs.
2. **The starting image.** Debian 13 by its digest, common tools such as Git with Git LFS, fonts, and Claude, Codex and
   OpenCode, each fetched by its own maker's installer in an exact version. Nobody is signed in.
   What is needed only meanwhile is written to memory, since space once written stays taken in
   every sandbox made from the image.
3. **A trial.** Only when a sandbox started from the image and every agent answered in it does
   `in-use.json` name the two, and only what that file names is used. So a setup that breaks off
   leaves what worked before, and pressing again goes on.

`core/sandboxes/data/maker.go` holds the versions and the digest. **Raising them there, in a
release of qbs, is what refreshes them:** the image is named for all that it is made from, so
Setup then offers the newer one. Sandboxes that exist stay as they are. Agents do not
update themselves in a new sandbox. Debian's own packages are those of the day the image is made.

## What a sandbox can reach

- Of the computer's files, only the folders that are named when it starts, to read only unless
  said otherwise. The computer enforces that, not the sandbox, so its administrator cannot
  change it.
- Never a whole disk, the home folder or a folder around it, or a folder of qbs's own:
  `~/.config/qbs`, `~/.qbs`, `~/.local/share/qbs`, and on Windows its program and its window.
  Open in those are only the skills, the agents' sign-ins and the kit that [workers](0006-workers.md) get. `ClosedHere` in `shared/data/closed.go` is the one place that
  names them all, so a folder that is new in one of them is closed until it is named there as open.
  Links are followed first, and the sandbox gets the folder that they lead to. Every start goes
  through `Counted`, which checks this.
- The public internet. Not the computer, private addresses, or the public addresses of a network
  the computer is in, which most networks with IPv6 have. Those are read when a sandbox
  starts, so a laptop that joins another such network meanwhile is not covered.
- Nothing in it can be reached, unless `Ports` of `Sandbox` names a port when it starts. Then this
  computer reaches it at `127.0.0.1`, or the other address of its own that `Ports` names, and no other
  computer does. Forgejo uses that ([ADR 0007](0007-forgejo.md)), and
  so does a project that is open [at an address](0008-chat.md#a-project-at-an-address), and
  [the sign-in](0006-workers.md#the-sign-in) for as long as it takes.

`core/tests/sandbox_test.go` holds this with real sandboxes, as administrator.

## Other images, and disks that stay

- `Image` of `Sandbox` starts it from another image than the one with the agents, named by its digest.
- `Disks` gives it a disk that stays when it goes: a file on this computer that one sandbox at a time
  can have. A database belongs on one, not in a shared folder.

## Removing them when something is broken

Setup's Remove deletes the folder whatever is wrong with it, since a broken program is a reason to
remove it. What could not be ended is named. It may go on without its files until the computer
restarts, which is why each sandbox is ended first. On Windows its files cannot be deleted while it
runs, and qbs then says to restart first.

## Memory and disk

- 4 GB of memory at the start, 8 at most while it runs, and at most 32 GB of disk, unless the
  user chooses otherwise. A trial with six real projects gave these numbers.
- A sandbox keeps the memory it once used, so each one that runs counts with all it has now.
  2 GB stay for the computer. Growing asks for room again. When there is none, nothing starts, and qbs says why.
- The disk is a ceiling. Setup shows what is really taken. Each sandbox begins with a whole copy
  of the image, about 1.7 GB, because neither ext4 nor NTFS shares copies.

## Where the test runs

Only with `QBS_TEST_SANDBOXES=1`, since it downloads the image and takes 3 GB of memory for some
minutes. Those of Forgejo take 1 GB. GitHub's `ubuntu-latest` and `windows-latest` can both run sandboxes, and
`.github/workflows/sandbox.yml` does so when a pull request changes what makes them, and at every
promotion. On Ubuntu the workflow first lets everybody use KVM.
