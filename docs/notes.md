# Notes on the page

## Your notes

**Your notes**, below the lanes of the [workshop](workshop.md), holds the notes that belong to no project: every Markdown and HTML
file in your notes folder that is in no project's folder, and what **New note** there makes, in
`Loose notes/`. Search finds them. A Markdown one can be changed, moved to a project's research
or specs, or made into a backlog item; an HTML page is only shown. A project's folder is one with a card or with a
`backlog`, `specs`, `research`, `artifacts` or `memory` in it. Change the notes folder in
Setup, and this list is that of the new folder.

qbs keeps [versions](adr/0004-note-versions.md) of them, as of a project's notes. What you deleted,
moved to a project or made into an item is under **Deleted**, beside **New note**. The pictures and
other files beside them have no versions.

## Unsaved text

Text that is not saved is kept by the browser, one for each note. A second window that changes
the same note says that another has unsaved text, keeps its own only while it is open, and
asks before it closes.

## Saving them elsewhere

qbs saves your notes in the Forgejo that is connected, and on GitHub if you turn that on in Setup:
each time in one private repository, `qbs-notes` or the one you name, with a branch for each project.
**Saved notes**, which the line at the top of the workshop opens, says how that goes and what is only on
this computer.

- **A Forgejo on this computer** gets the notes of every project, by itself. **GitHub**, or a Forgejo
  on another computer, gets those of the projects you say yes to. Of the others it gets nothing, not
  even their names.
- **Before each time**, qbs asks whether the repository is private, and sends nothing otherwise.
- **A file that seems to hold a key or a password** stays on this computer, and so do all its versions
  up to then. The page names the file and the line. Take the key out and save the note: from then on it is
  saved. If there is none in it, press **No key in it**. qbs does not find every key, and does not
  see what a picture shows.
- **Text over 4 MB and other files over 1 MB** are not saved. The page lists them, and they are only in
  your notes folder. What one held while it was smaller may still be saved.
- **Pictures and other files beside your own notes**, which belong to no project, are not saved either.
- **What you delete or change there by hand** changes nothing here. qbs stops saving to it and asks
  you to press **Begin again**. It never overwrites it.
- **To get notes back**, on this computer or a new one, see [Getting everything back](getting-back.md). Every
  version since you turned it on comes, and those from before of notes that you still had.

[docs/adr/0008-saving-notes.md](adr/0008-saving-notes.md) has the reasons.

## Backups of your own

A backup of your own can say how it went in `Saving status.md`, in
the folder it saves: `**No problems.**`, or `**Needs attention.**` and what is wrong on the
same line. The page reads that file in the notes folder, in the folders you moved from and
in `~/vault/` and `~/qbs-notes/`, and shows a problem, or a report more than 7 days old.
While the notes folder has none and qbs saves nothing online, New project marks the project's card `save-online: false`
and `save-online-asked: false`.
