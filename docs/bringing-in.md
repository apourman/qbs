# Bringing in a project

A project that you already have, in another folder, in WSL or only on its code server, becomes one of
the projects in qbs with its code, its whole history, its notes and what Claude remembers. The original
is only read, and stays as it is. **Bring one in** in `qbs app` shows what would be copied and what
would stay, before anything starts. In a terminal, `qbs bring` does the same:

```sh
qbs bring ~/old/lantern                                   # look
qbs bring ~/old/lantern --with .env --apply               # bring it in, with a file that Git ignores
qbs bring '\\wsl.localhost\Ubuntu\home\me\lantern' lamp   # from WSL, with qbs on Windows, as lamp
qbs bring https://git.example.com/me/lantern              # from its code server
qbs bring ~/old/lantern --notes-from ~/papers/lantern     # with a folder of notes outside it
```

To bring back all that has a copy online at once, see [Getting everything back](getting-back.md).

The project goes beside the others. Your choices on Setup say where its notes go.

## What comes along

- **All commits, branches and tags.** The branch that the folder is on is the one you see. When the code
  server has newer commits of a branch, the project gets those. When both have commits that the other
  lacks, it gets the folder's, and the server's are in `origin/<branch>`.
- **The notes,** from beside the code or from the notes folder of the qbs there, with their dates.
  Links between them that name a hidden folder change, as when you [move notes](moving-notes.md).
  A project without notes gets empty folders for them, and is in the menu like any other.
- **What Claude remembers,** with [Claude's own settings](claude-memories.md) made anew for this place.
- **What you pick of the files that Git ignores,** with their dates and the right to run them. The page
  has settings such as `.env` ticked, and nothing else.
- **The connection to the code server.** On Windows the project reaches your connected Forgejo or GitHub at
  its web address, signed in as [New project](../app/README.md) does it. Elsewhere, and for any other server, its
  address stays. qbs tries it, and says when it does not work yet. When it does not answer, the
  branches are as in the folder. qbs goes to no address that would run a program or that is a shared
  folder of another computer.
- **Large files that Git LFS keeps.** To use them, Git LFS has to be installed here too. From a code
  server alone, they come only when it is. Otherwise qbs says how many are only small text files, and what gets them.
- Its name and email for commits, its other remotes, and whether it has a copy on GitHub.

## What stays

- Changes that are in no commit, stashes, commits on no branch, and the folders of open worktrees. The
  worktrees' branches come along.
- Hooks and other settings of its Git, which can start programs.
- Submodules. Get them with `git submodule update --init`.
- Links that lead out of a folder of notes, and memories that Claude keeps in one folder for all projects.
- A folder outside the project that its links or settings lead to, until you say yes to it, on the page
  or with `--notes-from`. Such a link or setting can name any folder, so look at what is there first.
  Links into the project's own folder in the notes folder need no yes.
- Claude's and Codex's conversations.

## Good to know

- qbs starts nothing that belongs to the original, and does not write there, not even Git's index. For a
  moment it keeps a folder of its own in the temp folder of the computer or WSL that the project is on.
- It warns when a session seems to work in the project: when Claude Code or Codex wrote something about it
  in the last 10 minutes.
- When something breaks off, do the same again. It goes on from there, and keeps what you changed in
  the new project meanwhile.
- The code has today's dates, since Git keeps none. Its files are the same to the last byte, on Windows too, with the same ends of their lines.
- **Names that Windows cannot have,** such as `a:b.txt`, or two that differ only in capitals, are named, and
  a project from a folder does not come before they are changed.
- **Links in the code** are small text files on Windows, unless Developer Mode is on. Git keeps them as links.
- A folder without Git, one with only a part of its history, and a worktree are refused, with what to do.
- From WSL it takes about half a minute for 20,000 small files. The Linux there needs `git`, and GNU's `find`
  and `tar`, as Ubuntu and Debian have.
