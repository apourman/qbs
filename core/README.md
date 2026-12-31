# The core of qbs

What qbs does, without a way in: the rules, use cases and stored data of every feature. The
[commands](../cli/README.md) and the [page](../app/README.md) call its use cases, so both
follow the same rules. It is a library in the repository's Go module.

```mermaid
flowchart LR
    C[cli and app] -->|use cases| Q[core]
    Q <-->|work and notes| P[Project folders and notes folder]
    L[Claude Code and Codex logs] -->|token counts| Q
    Q -->|new repository and commits, and the notes| F[Forgejo]
    Q -->|new repository with its first commit, or a deploy key for the copy, and the notes you chose| G[GitHub]
    F -->|keeps the copy| G
    Q <-->|makes and runs sandboxes| M[microsandbox]
```

Each directory is a feature: `workspace/`, `skills/`, `agents/`, `backlog/`, `notes/` (where a
project's notes are, which every other feature asks, moving them, changing them,
[keeping their versions](../docs/adr/0004-note-versions.md), [saving them in Forgejo and on GitHub](../docs/adr/0008-saving-notes.md), [where Claude keeps its memories](../docs/claude-memories.md), and the loose ones of no project), `overview/` (every project on one page, a project's releases,
qbs's icon and its installation on Windows), `projects/` (making a new project, [bringing one in](../docs/adr/0010-bringing-in.md), the setup they need, and keeping its code saved),
`leftovers/`, `sandboxes/` (making small virtual machines ready for agents), `forgejo/` ([the code server that comes with qbs](../docs/adr/0007-forgejo.md)), `lanes/` ([the chat of a project](../docs/adr/0008-chat.md) and the [workers](../docs/adr/0006-workers.md) that build things in them), `usage/` and `selfupdate/`. `shared/` holds how features start Git, how they read a project that is elsewhere or in WSL, the limit on
reading a project's files, how a file of a qbs release is downloaded and checked, which of two
releases is older, how a qbs says which version it is and how a program takes the place of an earlier one, and how a feature says whether what it
installed is older than qbs, and how sandboxes are started
([docs/adr/0005-sandboxes.md](../docs/adr/0005-sandboxes.md)).
`workflows/` runs several features in order to make a project, to bring one in, to bring code and notes back from their copies, to save one in Forgejo, to start and connect Forgejo, to update from the page, to finish an update, to make a backlog item of a loose note, to have an item built by a worker and to remove a project. The
layer rules are in
[docs/adr/0001-project-structure.md](../docs/adr/0001-project-structure.md).

## Tests

`make test` at the repository root runs them.
