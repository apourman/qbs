# Moving a project's notes

`qbs notes move`, in any folder of the project, shows what it would move from the code folder to
the notes folder, how much that is, and whether a session seems to work there now. Nothing moves
until you add `--apply`. **Move…** on the project's page in `qbs app` does the same.

```sh
qbs notes move               # look
qbs notes move --apply       # copy, compare every file, use the new place
qbs notes move --back        # use the old folder again
qbs notes move --delete-old  # delete the old folder
```

- Every file keeps its content and date. Only links that lead to another note through a hidden
  folder, such as `../../.specs/shop/spec.md`, change, to `../../specs/shop/spec.md`. Links to
  the code do not, and no longer lead there.
- A move that is cut off leaves the old notes in use. Run it again to finish.
- When the notes folder has another version of a note already, nothing moves and qbs names it.
- Links in the code folder are followed. What is in the notes folder already stays as it is but
  for its links. Deleting the old folder then removes only the link.
- While the old folder is there, an agent with an older qbs, or with none, still uses it.
  `qbs notes move` names what was written there since. It is copied to the notes folder before
  anything is deleted. A note changed in both places is kept twice, the second with
  "(from the old folder)" in its name.
- A note that you deleted or renamed in the notes folder goes for good with the old folder, and
  `qbs notes move` names it. When a whole folder of notes is gone there, nothing is deleted.
- Going back takes along what was written in the notes folder since. Notes you deleted or renamed
  there are back under their old name.
- A new card says `save-online: false`, so a backup that heeds it keeps these notes on this
  computer. A card that was there keeps its line.
- What Claude remembers stays where Claude keeps it.
- A session counts as working when a note, or Claude's log of the project, changed in the last 10
  minutes.
