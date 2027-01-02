# The Forgejo that comes with qbs

Someone new has a home for code and notes from the first minute: a [Forgejo](https://forgejo.org)
that qbs runs in a sandbox of its own ([ADR 0005](0005-sandboxes.md)), since its makers offer
no Windows program. Who has a Forgejo connects that one, and qbs starts no second.

## What runs

The official image, unchanged, by its digest: 15.0.15, the long-term version, without root.
`core/forgejo/data/server.go` names it. qbs is MIT and Forgejo GPL; qbs downloads the image from
its makers and runs it as a program of its own. Nobody with legal knowledge has checked that yet.

- **Reached from this computer only,** at `http://127.0.0.1:<port>`. qbs picks the port once, among
  those that systems do not hand out by themselves, and keeps it: every project saved there names
  it. A number and not `localhost`, so that it shares no cookies with a Forgejo of the user's own.
- **Nobody signs up, and nothing is shown without signing in.** SSH, Forgejo's own test runs and its
  daily look for updates are off. It reaches the internet, for copies on GitHub, but not the
  computer's network.
- **The account** `me` is Forgejo's administrator, with a password that qbs makes up. Setup
  shows it and changes it, for which qbs makes an administrator's key and deletes it again.
- **The key** of qbs has the rights that Setup asks of a user's own Forgejo and is kept as that
  one is, by the same use case. So the rest of qbs sees one connected Forgejo, whosever it is.
- **No secret is in a command's arguments, environment or log.** microsandbox keeps what commands
  print in a file, so a key that Forgejo makes comes out mixed with a pad that qbs sent in and used
  once. qbs makes up the password itself. That one goes over the local address.

While it is off, any program on this computer can answer on that port. qbs takes what answers for its
Forgejo only while the sandbox runs, and otherwise sends it neither key nor password.

## It runs while qbs works with it

It runs exactly while it is the one that is connected and a qbs runs. There is no other switch:
turning it off is disconnecting it. `app/`'s page starts it, looks after it every minute, and ends
it when qbs is told to stop, with Ctrl+C included. The qbs that takes over after an update finds
it running.

Several qbs can run, one for each folder. Each holds a lock on `users.lock`, which the system
lets go of when a qbs dies, and the last one ends Forgejo. Starting and stopping take turns with
`turn.lock`. When qbs is killed, Forgejo goes on until the next qbs has started and ended.

Each start is a new sandbox and each stop deletes it, so that nothing is kept in one. It has 1 GB
of memory, which was enough for a push of 300 MB, and uses 230 to 370 MB.

## Where its data is, and why it is safe

`~/.qbs/forgejo/data/` holds all of it: `disk.raw`, a disk with a file system of its own, and
`account.json` with port, name and password, which only the user can read. It is beside
`sandboxes/` and not in it, so removing sandboxes leaves it. The file says 256 GB and takes what
is written.

A database breaks when two machines write to one shared folder. This is no shared folder: the disk
belongs to one sandbox, whose own Linux keeps the locks, and microsandbox refuses it to a second
one while the first has it.

**A sandbox that is ended hard loses nothing** that Forgejo had confirmed. By itself that was not
so. In a trial with Forgejo's own settings, repositories made in the last seconds were gone, some of
Git's files were empty, and one that was killed right after its first start never started again. So:

- SQLite's journal is `DELETE` in place of `WAL`, with which this Forgejo waits for the disk at each
  change, and Git gets `core.fsync=all`.
- What nobody waits for, such as large files, is written after a second in place of up to 30.
- A new Forgejo is made in `new/`, stopped, and only then renamed to `data/`. One that was cut off
  is begun anew. While it is made it does not wait for the disk, which takes 5 seconds in place
  of 20.

`core/tests/forgejo_test.go` kills the machine while repositories are made, and wants each one that
was confirmed to be there and whole. Where the disk or the account file is missing, qbs says so
and never makes an empty Forgejo in its place.

## Updating it

Raising version and digest in `server.go` is all that a release needs. A Forgejo changes its data when a
newer one starts with it, and an older one then refuses it. So `update.go` does it when Forgejo is
started, in this order. One that runs keeps its version until it is stopped.

1. The new image is downloaded, while nothing has changed. Without internet, or after 5 minutes, it ends
   here. The sandbox that downloads it holds Forgejo's port, as each sandbox of that name does: a running one
   is what says that no other program answers there.
2. The disk is copied to `before.raw`. Of its 256 GB only what was written is read and takes space, which
   Linux and Windows each tell in their own way. The copy is made outside any sandbox, bit by bit, so it
   needs neither of the two Forgejos.
3. `release.json` gets `next`: from now on the copy counts and not the disk.
4. The new one starts. Once it answers, `release.json` names it.

When a step fails, the copy takes the place of the disk with one rename, and the older image starts. The
failure is written down, so that not each start tries again; after a day, or with another version, one
does. When qbs or the computer ends in between, the next start finds `next` and goes back first. If the
sandbox went on without qbs and answers, the update is done.

An older qbs beside a newer one starts what `release.json` names, never its own older one.

Tried on 30 December 2026: from the long-term version before, 11.0.16, to 15.0.15, and then with an image that
refuses the disk. `core/tests/forgejo_test.go` does both.

## Where the code is

- `core/forgejo/`: the Forgejo that comes with qbs, and only that. `projects/` works with whichever
  is connected, and `Connected` is the port through which `forgejo/` asks it where that is.
- `core/workflows/`: `StartForgejoUseCase` makes sandboxes ready if they are not, sets Forgejo up and
  connects it. `UseOwnForgejoUseCase` and `StopUsingForgejoUseCase` change the connection, then
  stop the one that no longer counts.

## Saving projects in it

New projects go to it unless the user chose otherwise, and `CreateProjectUseCase` sets it up and
starts it first. Where this computer cannot run sandboxes they go to GitHub, as before.

- **Git asks qbs for the key.** A project saved in it names `qbs git-credential` as its credential
  helper, in the project's own Git settings. qbs answers only for the address of this Forgejo,
  while qbs works with it and its sandbox runs, so a `git push` asks for nothing then and sends no
  key otherwise. The key stays in qbs's file and in no Git setting. The same holds for
  `forgejo-api.sh`, which asks in the same way.
- **Where qbs signs in itself, only the user's own Git settings count.** To push and to fetch, Git works in a small
  repository that qbs makes for the moment in the project's `.git`, with the project's branches, tags and commits
  (`core/projects/data/between.go`). qbs then writes in the project what Git wrote there: what `origin` has, tags that
  are new, and where branches go. What changed in the project meanwhile stays as it is.
  - **A partial clone** gets what it lacks in the same way, from the address that it came from, when its large files
    are looked for or a worker needs its history. A look at its commits alone goes to no server: `GitEnviron` in
    `core/shared/data/gitenv.go` has Git stay on this computer wherever it is not told otherwise.
  - **What is new before a worker starts** comes so too, when Git would fetch `origin` from this Forgejo, whatever
    its address is called. `lanes/` asks for it through its port `CodeServer`. From any other server Git fetches as
    the project has it, and does not sign in to this Forgejo on the way.
- **What a worker brought in is sent by itself,** by a look every 20 seconds at the branches that
  have a worker's commit which `origin` lacks. It is a look and no step of bringing in, so it
  also tries again after a failure, and after a restart. Only `next` and the main branch go,
  each only when it has such a commit, and without tags. Commits of the user's own are theirs to
  send, and the page counts them.
- **Nothing of a project runs** while qbs sends without being asked: hooks and the file monitor are
  off, as for bringing in ([ADR 0006](0006-workers.md)).
- **Large files go first, by qbs's own hand** (`core/projects/data/large.go`). See [below](#large-files).
- **The copy on GitHub is Forgejo's push mirror** with a key of its own, as New project made it
  already. The page reads it back from Forgejo, which says why the last one failed, and asks GitHub
  for its branches only for a project whose copy is on. A repository on GitHub that was there is
  taken only when Forgejo has all its branches and tags, since a mirror overwrites and deletes
  (`git push --mirror`). Sending again goes where the copy already goes.
- **A runner runs what arrives.** The Forgejo that comes with qbs has none. A Forgejo of the
  user's own, or a GitHub copy, that has one runs the project's workflows on what qbs sends by
  itself, a worker's changes to them included.

### Large files

The history has only a pointer to a file that Git LFS keeps, and Git LFS sends the files themselves from a hook.
qbs runs no hook of a project's, so without the following they would stay on this computer alone.

- **qbs sends them itself,** through the address that Forgejo has for Git LFS. It reads the pointers of all that is
  saved or about to be, asks which files are missing, and sends those from the project's `.git/lfs/objects`, each
  read through first and compared with the size and SHA-256 of its pointer. They are streamed, and not all in memory.
- **To that Forgejo alone.** The address is made from the one that the history goes to. `.lfsconfig`, the
  settings of Git LFS and the addresses in the server's answer are not used, so none of them can lead the key away.
- **Before the history,** so that nobody finds a pointer there to a file that is on its way. When Forgejo does not
  take one, or this computer does not have it, the history goes all the same: it was saved before too.
  When qbs ends in the middle, or Forgejo is gone, both wait for the next time, since nothing sends a large file
  by itself once the history is there.
- **What is missing is asked anew** each time the project's page opens, and nothing is said to be saved from memory. A
  `git push` of the user's without Git LFS leaves them out too.
- **The Forgejo that comes with qbs has `LFS_START_SERVER` on,** which is off unless it is said. One that runs since
  before takes them from its next start on.
- **The copy on GitHub gets none:** Forgejo sends large files only where it signs in with a password, and
  that copy has a key. qbs sends nothing to GitHub in its place, so the page says it.
- **Getting them back** is left to the user's own Git LFS, and qbs counts what is still a pointer. Without
  `GIT_LFS_SKIP_DOWNLOAD_ERRORS`, one file that the server lacks would keep the whole project from coming back.
  A project that moves to another Forgejo remembers where it came from, since its files may still be there alone.

## What later work builds on

- **Saving notes** is built: [ADR 0008](0008-saving-notes.md). No project takes the repository for
  them, also while it is empty, since its copy on GitHub would send the notes on.
- **The disk** cannot be made larger yet.
- **The lane.** `ShowCopiesUseCase` says how a project's copies are, and asks GitHub at each call for
  a project whose copy is on.
