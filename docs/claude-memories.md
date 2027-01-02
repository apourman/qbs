# What Claude remembers

Claude Code keeps what it remembers about a project in a folder named after the path of the code,
below `~/.claude/projects/`. `qbs notes move memory` has it keep that with the project's notes, in
`memory/`, once those are [in the notes folder](moving-notes.md). **Keep them with the notes…**
under "What Claude remembers" on the project's page does the same.

A project made with New project keeps them with its notes from the start. It has nothing yet, so
nothing is copied, also where Claude's folder for that path still holds something, such as from a
deleted project.

```sh
qbs notes move memory               # look
qbs notes move memory --apply       # copy, compare every file, change Claude's settings
qbs notes move memory --back        # put the settings back and use the old folder again
qbs notes move memory --delete-old  # delete the old folder
```

- qbs shows each line it would change before it changes any, and changes nothing without your yes.
- The old folder stays until you delete it. Going back works after that too, and takes along what
  Claude wrote since.
- A session that runs meanwhile uses the old folder until it ends. qbs names what it wrote there.
  Run `--apply` again to add that to the notes. It comes along before the old folder is deleted too.
- Where both places have another version of a memory at the start, nothing changes and qbs names it.
  Later both are kept, as with [other notes](moving-notes.md).

## What changes in the settings

One line in the project's `.claude/settings.local.json`, the file for this project on this computer
alone:

```json
{ "autoMemoryDirectory": "/home/sam/qbs-notes/recipe-box/memory" }
```

- Every worktree of the project uses that one, except on Windows. There Claude looks in each
  worktree by itself, so qbs writes the line in all of them, and says when a new one lacks it.
- Where Git does not leave that file alone yet, the repository's `.git/info/exclude` gets a line
  for it. When Git keeps the file, nothing changes, since the path would go wherever the code goes.
- Going back takes out the line and leaves the rest of the file as it is. A folder that the
  file named before comes back. qbs remembers this in `~/.config/qbs/memories/`, by the path of the
  code. After the code folder is renamed, take the line out by hand to go back.
- Claude uses the line once you have said that you trust the project's folder, which it asks
  the first time you work there.
- qbs leaves alone a project whose shared `.claude/settings.json` names a folder for memories: that
  folder came with the code. Nor does it follow a project's settings to another computer, or change
  them there, unless the folder is in your notes folder.
- When your own settings name one folder for all projects, qbs copies all of it and never deletes it.
- Claude writes every character of the code's path but letters and digits as a dash in the name of
  its folder, so `repos/a-b` and `repos/a/b` share one. When another such folder of code is there, or
  Claude ran in one, qbs names it, copies the folder and never deletes it. Bringing a project in or
  back then copies nothing from a shared folder of this computer.
- The line has the folder's real path. Through a link Claude reads its memories and refuses to
  write them, so a link from its folder to the notes is not enough.

## In a sandbox

There every project may have the same path. `claude --settings` takes the same line and counts
before all files but an administrator's, so [workers](workers.md) remember in the project's notes once its memories are there. `MemorySettings` in `core/shared/domain/notes.go` writes it.

## Other agents

Codex keeps its memories in one store for all projects and has no such setting. OpenCode has none. Both
can read these as files: `qbs notes memory` prints the folder.
