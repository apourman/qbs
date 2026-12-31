# Versions of the notes

While it runs, qbs looks at every project's notes, and at those of no project, once a minute and keeps what changed, whoever
changed it: a person on the page, an agent or Obsidian. It also does so right before and after
each change made on the page, and when somebody looks at versions. A note's page lists what the
note was, shows what changed, and brings any of it back.

Git would write on when qbs ends under it, so a qbs that is told to stop, also for an update's
restart, first finishes the project that the look is at and begins no other. A signal to qbs alone
is the same. Ctrl+C in a terminal reaches Git too, which ends with it, and that version is made
at a later look. A second Ctrl+C ends qbs at once. A qbs that is killed can leave its Git to go on.

## Where they are

Each project has a bare Git repository of qbs's own,
`~/.local/share/qbs/versions/<project>-<hash>.git`, on Windows too. That is not the folder of
qbs's settings, which `qbs uninstall` removes: versions stay, as notes do. The name is that of
the project when it got the repository, with a hash of the path of its code folder, and never
changes. The notes of no project have one too, `loose-<hash>.git`, for the notes folder.

- The branch `main` holds them, a commit for each time something changed. There are no other
  branches or tags, and commits are never rewritten. `refs/qbs/` has the history that is saved
  elsewhere ([ADR 0008](0008-saving-notes.md)).
- In its tree a note has the path that people see, whatever folder it is in:
  `backlog/items/001-a.md`, `specs/auth/spec.md`, `research/…`, `artifacts/…`, `memory/…`. That
  of a note of no project begins with `loose/`, then comes its path in the notes folder.
- The author is `qbs <qbs@localhost>` and there is no message, so nothing about the user is in
  a commit.
- It uses SHA-1, which GitHub needs. Its folder is readable by the user alone.

`git archive main` gives all notes as they are now. `main` is not to be pushed: it has every
version, also one with a password in it.

The notes are written with `git fast-import`, straight from the files. The repository has no
files checked out and no `.git` appears near the notes. The notes folder may be a repository of
the user's own: qbs reads its files, skips every `.git`, and starts Git without the user's
settings and hooks and with its own repository named, so its Git commands never touch theirs.
All that goes into their `.git` is the small file named below.

## Whose they are

Two small files tie versions to a project, so that they follow it to another name or place, and
no other project that gets its name has them:

- `qbs-versions` in the project's `.git` folder, or `.qbs-versions` in a folder without one,
  names the repository. Git does not show it, and a clone does not get it.
- `qbs.json` in the repository says which folder that was when qbs last looked. It is not
  pushed. When the folder has another name, the first file still leads here, and the second
  is set right. A copy of a project has the first file too, but the folder that the second one
  names still is the original, so the copy gets a repository of its own.

A folder in the right place without the first file is either the same project, cloned again, or
another one. It counts as the same when one of its notes is what was kept last, or one that was
deleted and is back. While it has no notes of its own it cannot be told: the old notes are under
**Deleted**, so that lost ones can be brought back, nothing new is taken into their versions
except a memory or a list of notes that somebody changes or
deletes on the page, and nothing is saved online.
Otherwise it gets a repository of its own. The old one stays on the disk, and nothing shows it.
In either of the last two cases, and when a deleted note comes back, an earlier yes to saving
online no longer counts, that of a card from before too, and qbs asks again. A card from before
does not count either for a new project with the name of one that was renamed or deleted.

A linked worktree has its mark in the folder that Git keeps for it alone, which goes with the
worktree. A submodule has no such place, so its versions stay with its path.

`qbs.json` also remembers the project's folder in the notes folder, and the text of its card.
When that whole folder was deleted, the notes still belong there, and the first one that comes
back or is written on the page brings the card along. After a rename the card still has the old
name of the code folder, and the notes are found all the same. qbs never makes the notes folder
itself again, since it may be on a disk that is not connected.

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
- A project's card, apart from its last text.
- What is in the notes folder beside the notes of no project, such as their pictures. That folder
  can be any the user has, and versions are to go online later, so only what the page shows as a
  note is kept.

The first look copies every note, so the versions take about as much room as the small files
among the notes, packed.

## Bringing back

`BringBackNoteUseCase` puts a version only where a note had it, so that a request can write nothing
anywhere else. It keeps the note as it is first, and replaces it only while the file still
has that content, so a second press takes it back. It refuses when the note as it is now is too
big to keep. For what makes no version, such as a missing Git, saving on the page goes on, since
that is what the person asked for.

A note counts as deleted when its path is gone and no note with the same content came in the
same version. One of no project that was made into a backlog item, or moved to a project, counts as
deleted too, and can come back beside it. Notes that went at once can come back at once. When all notes of a project are
gone, Home says so, since the project itself is then no longer listed. If they were on a disk
that is not connected, they are recorded as deleted and as back again once it is.
