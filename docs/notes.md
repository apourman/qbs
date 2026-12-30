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

## Backups

qbs keeps versions on this computer, but no backup. A backup of your own can say how it went in `Saving status.md`, in
the folder it saves: `**No problems.**`, or `**Needs attention.**` and what is wrong on the
same line. The page reads that file in the notes folder, in the folders you moved from and
in `~/vault/` and `~/qbs-notes/`, and shows a problem, or a report more than 7 days old.
While the notes folder has none, New project marks the project's card `save-online: false`
and `save-online-asked: false`.
