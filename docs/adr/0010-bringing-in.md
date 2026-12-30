# Bringing in a project

A project that exists elsewhere becomes one of the projects in qbs. [docs/bringing-in.md](../bringing-in.md)
is the guide for users.

## The promise

**The original is only read, and nothing of it runs.** It is the user's work, and may be the only copy.

## A stand-in for its repository

Git in the original's own folder would run what its settings name (`core.fsmonitor`, a filter, a hook) and
refresh its index, even for `git status`. So no Git command gets that folder as its repository. qbs copies the few
small files that say where the branches are (`HEAD`, `packed-refs`, `refs/`, `index`, `info/`, and those of each
worktree) to a temp folder on the same system, writes a settings file of its own there with plain values
only, and has that repository read the original's commits (`objects/info/alternates`). Every look, and the bundle with the
history, comes from there. Submodules are left out of `git status`, since Git would run inside them.

Settings come along by a list of names (`Config.Comes`), since one that qbs does not know may start a program.

An address in those settings can itself run a program, be read as a choice of Git's, or name a shared folder
of another computer, where Windows signs the user in. Git goes only to those that `Reachable` allows, and
the others stay behind. Likewise the commits may be in one other repository, but not in one that leads on to
a third, and of Git LFS's folder only files and folders named by numbers come.

## From WSL, by its own programs

qbs on Windows reads a project in WSL with `wsl.exe` and the `find`, `tar` and `git` there. Measured on
30 December 2026 with 20,005 small files, 85 MB, to a folder on `C:`:

| Way | Time | Links, right to run |
| --- | --- | --- |
| `tar` through `wsl.exe` | 31 and 35 s | kept |
| `\\wsl.localhost` | 189 s | Windows cannot read where a link leads, and does not see the right |

Two things about `wsl.exe` shape `core/shared/data/original_wsl.go`. It refuses some arguments, such as an empty one,
so commands go in through its input. It also stops handing on what a program prints while that program does not
read its input, so `tar` gets its whole list of files first.

## Order

1. The code is built in a hidden folder beside the projects. It gets its place once it is whole, and says in its own Git
   settings (`qbs.bringing`) where it comes from.
2. The files that the user picked, then the notes, which are built in a hidden folder of the notes folder in the same way.
3. Claude's settings for the project name the new folder of memories, and `qbs.bringing` goes.

While `qbs.bringing` is there, the same project may be brought in again under that name and goes on from the
step that broke off. What came of the code is kept beside it (`qbs.came`), so the end still says it, and a file
that was written here since is not copied over. Files are copied until each has the size and date that it has in the original, so one that
changes meanwhile is copied again. The original stays, so qbs compares no content, unlike a move.

## Not done

- A folder without Git is refused: qbs would have to guess what belongs in the first commit.
- Dates of code files are not kept. Git has none, and copying the files instead would bring unsaved work.
