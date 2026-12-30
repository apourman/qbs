# The editor of the notes

Notes are changed on qbs's page, in an editor that is built into the program. It is
[CodeMirror 6](https://codemirror.net/), under the MIT licence.

## Why CodeMirror

A plain text box, as the board has, shows no Markdown and cannot show two texts beside each
other. That view is needed when an agent or Obsidian changed the note that a person is
writing in: `@codemirror/merge` shows both and lets the person take over single parts.
Obsidian may not be shipped, by its terms. Monaco is several times larger. Editors that show
Markdown as formatted text write it back in their own style, which would change lines that
nobody touched.

## How it is built

`tools/editor/editor.js` is the only file that knows CodeMirror. It gives the page two
functions, `edit` and `compare`. `tools/build-editor.sh` bundles it with the exact versions
in `tools/editor/package-lock.json` into `app/overview/presentation/codemirror.js`, about
570 KB, which is committed and embedded in `qbs`. So a build of qbs needs Go and nothing
else, and the page fetches the editor from qbs itself, the first time a note is changed.

Whoever changes `editor.js` or a version needs Node, runs the script and commits both. The
bundle's first line holds a checksum of what it was made from, and a test compares it. The
same test looks for each package and its version in `THIRD_PARTY_NOTICES.md`: when a version
changes, read its `LICENSE` again. Install scripts of packages do not run.

Building it in every build was the alternative. It would keep a made file out of Git, but
every contributor, the release and `go install` would need Node and the npm registry.

## How a note is saved

- The page gets a note with a version, a checksum of the file. `SaveNoteUseCase` writes only
  while the file still has it. Otherwise the page gets the file as it is and shows both.
- The page looks at the open note every three seconds, so a change made elsewhere shows by
  itself, or is announced when there is unsaved text.
- The new content goes to a file beside the note, which then takes its place, so no note is
  ever half written. Between the last look at the file and that moment another program can
  still write. No system lets qbs close that gap; it is far below a second.
- Text that is not saved is kept in the browser's `localStorage` under the note's path, with
  the version it was made from, and Home lists it. It never reaches a file until the person saves. It belongs
  to one browser and one address of qbs, so another window than the one it was written in,
  such as a browser instead of the Windows window, does not show it.
- The browser keeps one unsaved text for each note. A window that finds another's there leaves
  it, holds its own text in memory, says so, and has the browser ask before it closes.
- A path comes from the page, so the core checks it: only Markdown in a note folder, or of no
  project, opened with Go's `os.Root`, which no link leads out of. New names work on Windows and
  Linux.
