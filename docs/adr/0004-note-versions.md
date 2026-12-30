# Versions of the notes

While it runs, qbs looks at every project's notes once a minute and keeps what changed, whoever
changed it: a person on the page, an agent or Obsidian. It also does so right before and after
each change made on the page, and when somebody looks at versions. A note's page lists what the
note was, shows what changed, and brings any of it back.

## Where they are

Each project has a bare Git repository of qbs's own,
`~/.local/share/qbs/versions/<project>-<hash>.git`, on Windows too. That is not the folder of
qbs's settings, which `qbs uninstall` removes: versions stay, as notes do. The hash is of the
path of the project's code folder, so the versions stay together when its notes move to another
folder.

- The branch `main` holds them, a commit for each time something changed. There are no other
  branches or tags, and commits are never rewritten.
- In its tree a note has the path that people see, whatever folder it is in:
  `backlog/items/001-a.md`, `specs/auth/spec.md`, `research/…`, `artifacts/…`, `memory/…`.
- The author is `qbs <qbs@localhost>` and there is no message, so nothing about the user is in
  a commit.
- It uses SHA-1, which GitHub needs. Its folder is readable by the user alone.

So `git --git-dir <repository> push <address> main` is all it takes to save them elsewhere,
one project at a time, and `git archive main` gives all notes as they are now. A project that is
not to leave the computer is not pushed.

The notes are written with `git fast-import`, straight from the files. The repository has no
files checked out and no `.git` appears near the notes. The notes folder may be a repository of
the user's own: qbs reads its files, skips every `.git`, and starts Git without the user's
settings and hooks and with its own repository named, so theirs is never touched.

## Why Git

It packs texts that hardly differ into little room, finds renamed notes, compares words, and
can be pushed to Forgejo and GitHub. A format of our own would need all of that again, and a
Git library in Go is a large dependency for it.

Someone without Git gets no versions. Notes still work, the page says that Git is missing,
and the question before a delete says that the note cannot come back. The item that lets qbs
work without an installed Git has to bring the `git` program itself, not only what makes
projects: these commands are used here: `init`, `fast-import`, `for-each-ref`, `ls-tree`,
`log`, `cat-file`, `diff`, `count-objects` and `gc`.

## Looking every minute

Asking the system to report changes would need a dependency, does not work on a Windows disk in
WSL or a network disk, and would still need a look at each start. A look reads only names,
sizes and times, and then the files that differ. When a look is slow, the next one waits ten
times as long as it took. A change that is undone within the minute can be missed.

## What is not kept

- Text over 4 MB and other files over 1 MB, since pictures and 3D files hardly get smaller when
  packed. The page lists them under **Deleted**.
- Once the versions of a project take 512 MB, any file over 100 KB. Versions are never thrown
  away by themselves, so from there on they grow slowly, but without an end.
- Links, build output, and names that begin with `.git` or `git~`, which Git and the servers
  refuse. One such name would keep every other note out.
- What is in the notes folder and belongs to no project's note folder, such as a project's
  card or a note that belongs to no project.

The first look copies every note, so the versions take about as much room as the small files
among the notes, packed.

## Bringing back

`BringBackNoteUseCase` keeps the note as it is first, and replaces it only while the file still
has that content, so a second press takes it back. It refuses when the note as it is now is too
big to keep. For what makes no version, such as a missing Git, saving on the page goes on, since
that is what the person asked for.

A note counts as deleted when its path is gone and no note with the same content came in the
same version. Notes that went at once can come back at once. When all notes of a project are
gone, Home says so, since the project itself is then no longer listed. If they were on a disk
that is not connected, they are recorded as deleted and as back again once it is.
