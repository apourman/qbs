# Workers

A worker is Claude in a [sandbox](sandboxes.md) of its own. You give it an item of a project's
backlog, it builds that on its own copy of the project, and you decide what happens with the
result. The project's [chat](chat.md) starts workers too, and decides that for you. A worker cannot touch your files, your network or another project.

## Before the first one

1. **Setup** in qbs makes sandboxes ready.
2. In a terminal, `qbs workers sign-in` lets you sign in to Claude, once for every project. That is
   Claude's own command. qbs does not see your code or your key.

## Giving it an item

Open an item and press **Give it to a worker**. It starts from the staging branch of the project,
`next`, as your code server has it, or from the project's own branch when there is no `next`. So the
project needs a Git repository with at least one commit. Files that Git ignores do not come along.

The item shows what the worker does while it does it. You can close the page. Closing qbs, and an
update that starts it again, ends the worker and keeps what it had made.

## What it made

- **What it changed** lists every file. Open one to see the change.
- **Bring it into the project** adds the work to the staging branch on your computer, as one step in
  its history. That step sends nothing. In a project saved in the Forgejo that qbs works with,
  [its own](forgejo.md) or yours, qbs then sends the branch there by itself, within a minute, while
  it runs. When newer work, changes that you did not commit yet or files that Git ignores are in the
  way, nothing happens and qbs names the files.
- **Put a copy in a folder** gives you the files to look at or try first.
- **Give it to a worker again** starts anew, and leaves the earlier work behind.

A file that Git LFS keeps shows as a small text file after it came in. `git lfs pull` fetches it.

## Waiting for your check

A sandbox is Linux without a screen, a graphics card or 32-bit programs, so a worker cannot try
everything. It then lists what is left, and the item is not done until you press **I checked it**.
The board does not let you mark it as done before that, nor while a worker is at it.
Checking runs code that a worker wrote on your own computer, outside the sandbox. Look at what
changed first. Tests and build scripts are marked, since they run as soon as you test or build, but
any other file can run then too.

The project's page says what no worker can check there. **That is not so any more** makes qbs forget it.
A project that cannot be built in a sandbox gets no workers until you press **Try again**.

## What it takes

A worker's sandbox takes the memory you chose in Setup, 4 GB unless you changed it, while it works.
It is kept for the project's next worker, with the tools it fetched, and takes 1.7 GB of disk or more.
**Clear it** on the project's page deletes it, and the smaller one of the chat, which takes 1 GB of
memory while it is open and 1.7 GB of disk. So does removing the project from qbs.
What Claude kept for the project's workers goes too, so the chat cannot send earlier work back to them.

Three workers work at once, of all projects together. The next ones wait their turn.
