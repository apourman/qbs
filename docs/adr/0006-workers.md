# Workers

A worker is an AI agent that builds one backlog item in a sandbox ([ADR 0005](0005-sandboxes.md)),
on its own copy of the project. The user sees what it did and brings it in, or not.
[docs/workers.md](../workers.md) is the guide for users.

## The promise

**Nothing that an agent wrote runs on the computer unless the user runs it.** Every choice below
follows from that.

## How work goes in and comes back

No folder of the project is shared with the sandbox. Its history goes in and the work comes back
through the input and output of a command, as Git bundles.

1. qbs asks the code server for the staging branch, `next`, or else the project's own branch.
   When this computer has that branch further on, with work that was brought in and not sent yet,
   it starts from there. When both went on apart, the user joins them first.
2. The history of that branch goes into the sandbox. Files that Git ignores, such as settings with
   a password, stay out.
3. When the agent ends, what its copy is then becomes one commit. qbs fetches that into `made.git`,
   a repository of its own for each project, which has no files, hooks or settings of anyone's.
   Only a bundle is taken, and Git checks all that is new in it as it does what a stranger sends.
   A name that leads out of the project or into `.git` is refused there, and the work is not kept.
   Git 2.43 does not do that for a bundle by itself, so qbs has it look at the objects once more.
4. Changes are compared and merged in `made.git`. The project gets one finished commit on its
   staging branch, by a fast-forward, or nothing. Nothing is sent anywhere.

A project can have hooks and filters of its own that are files in it, which a worker may have
changed. So whatever Git does in the project for qbs runs without hooks and without filters, also
without the hooks that Git takes from its settings since 2.54. One
price: a file that Git LFS keeps shows as its pointer after it was brought in, until the user
fetches it.

`core/tests/lanes/data/worker_test.go` holds this with a worker that changes all of them.

## Who does what

| Part | What it does |
| --- | --- |
| `Agent` in `core/lanes/domain/` | An AI that can be a worker. `data/claude.go` is Claude. Another one implements the same four methods. |
| `Rooms` | The sandboxes of workers: open, put the project in, take the work out, watch, grow, close. |
| `Code` | Everything about Git on the computer. |
| `Lanes`, `Shift` | What is kept of each worker, and which ones this process runs. |
| `core/workflows/` | What a worker means for its backlog item. Lanes return events and know no backlog. |
| `app/lanes/` | `<qbs-worker>` and `<qbs-lane>`, two elements that any page of qbs can hold. |

`~/.local/share/qbs/lanes/` holds a folder for each project: its workers, `made.git` and copies.

## The sign-in

The user signs in once, with `qbs workers sign-in`, which runs the agent's own command on their
terminal in a sandbox. qbs hands the terminal over and reads nothing of it. The agent keeps its
sign-in in a folder that every worker's sandbox gets, and `core/lanes/data/signins.go` is the only
place that says where. So a worker can read it, and what the agent kept of other projects. Anthropic's
terms do not let qbs handle it, so qbs never opens a file there.

A worker can also write there, so Claude is told to read no settings, hooks, instructions, skills,
MCP servers or memory from that folder. Otherwise one project's worker would steer the next one's.

## What a sandbox cannot check

qbs does not try to detect it. Each worker ends with a report, `~/report.json`, and that says what
it could not build, test or run, and what of the project no worker can.

- **While something is left, the item is not done.** Only the user's own click on "I checked it"
  changes that. `UpdateItemUseCase` of the backlog holds it for every way in: it cannot be made without
  an `AskLane`, which it asks before it marks an item as done, and it refuses while a worker is at the
  item too. A second qbs that runs beside the first does not know its workers yet. Nor does a new worker take over work that is in the project unchecked. Whoever edits
  the item's file by hand is the user, and stays free to. No report, one that cannot be read, or a disk that was full counts as something left,
  and so does a limit of the project that the worker met and forgot to count for its own change.
- **How something looks or plays holds nothing up.** It is listed for the user to judge.
  Otherwise nearly every item with a page would wait, and the warning would mean little.
- **What a report says of the project** is on the project's page from then on, until the user says
  that it is not so, or presses Try again. Before the first report the page says that nothing is
  known yet.
- **To check before bringing in,** the user gets the files in a folder, without anything of Git's.
  Links in it are plain files that say where they led.
- **Changed tests and build scripts are marked,** by their names, beside words that any other file can
  run too, so that the mark is not taken for a promise.

## The sandbox is kept

A project's sandbox stops after a worker and serves the next one, on a fresh branch, with the tools
that were fetched. Two workers at once have one each. It gets 16 GB more disk when less than 4 are
free, and 2 GB more memory when an eighth is left, up to what the user chose. Clearing it, or removing
the project from qbs, deletes it. What workers made stays in `made.git`.
