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
- Before anything is copied, qbs looks for what is in the way. A link or a file where a folder
  is needed, or a folder where a note goes, stops the move, going back and deleting, and qbs
  names it.
- When the project's folder in the notes folder holds notes of no project, nothing moves, since
  qbs would list them no more. Move them to another folder, such as `Loose notes`, first. A
  project whose own folder is called `Loose notes` cannot move its notes.
- After a project's folder is renamed, what is still beside the code is not offered for a move
  while the notes folder has the project's notes under the old name, since what was written there
  would be left behind. qbs names that folder: rename it, and put the new `code:` in its
  `project.md`. The old folder beside the code then stays until you remove it. If the notes are
  another project's, one with notes of the same names whose code is gone, take the `code:` line
  out of its `project.md`, and put it back once yours have moved.
- On Windows, and on a Windows disk in WSL, a note renamed only in capitals is still the same
  note.
- Links in the code folder are followed. What is in the notes folder already stays as it is but
  for its links. Deleting the old folder then removes only the link.
- While the old folder is there, an agent with an older qbs, or with none, still uses it.
  `qbs notes move` names what was written there since. It comes to the notes folder before anything
  is deleted. qbs replaces no note there: a second version gets "(from the old folder)" in its name,
  or "(from the notes folder)" when you go back to an old folder that changed.
- When a note that was moved is not in the notes folder any more, since it was deleted or renamed,
  the old folder is not deleted before you agree to lose its old copy too. The page names such notes
  when it asks, and in the terminal you add `--with-missing`.
- When a folder of notes became a link after the move, or one place is inside the other, going back
  and deleting change nothing and say so. A folder in the notes folder that is a link
  itself gets no notes.
- A link among the notes that leads to something in the same folder, such as `research/`, is copied
  as it is. With any other one inside a folder of notes, qbs changes nothing and names it.
- Going back takes along what was written in the notes folder since. Notes you deleted or renamed
  there are back under their old name. What was in the notes folder before the move stays there, and
  links that the move changed in it stay changed.
- A new card says `save-online: false`, so a backup that heeds it keeps these notes on this
  computer. A card that was there keeps its line.
- What Claude remembers stays where Claude keeps it, until you
  [move that too](claude-memories.md).
- A session counts as working when a note, or what Claude Code or Codex writes down of a session
  in the project's folder or one of its worktrees in `.claude/worktrees/`, changed in the last 10 minutes.
- Two moves of one project take turns, also when one is in the terminal and one on the page.
