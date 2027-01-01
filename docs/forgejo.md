# The Forgejo that comes with qbs

Forgejo is a code server: it keeps your projects with their whole history and shows them on pages
of its own. qbs can run one for you on this computer, and it is where new projects are saved
unless you choose otherwise. You need to set up nothing: your first new project makes
[sandboxes](sandboxes.md) ready if they are not, downloads Forgejo (about 80 MB more) and makes your
account. In Setup, **In the Forgejo that comes with qbs** and **Start it** do the same beforehand.

- **Only you, on this computer, can reach it.** Setup has a button that opens it, and shows the name
  and password it asks for. You can change the password there or in Forgejo.
- **It starts and stops with qbs**, and is at the same address each time.
- **It takes** about 0.3 GB of memory, 1 GB at most, and the disk space of what is saved in it. Setup
  shows both.
- **Your notes are saved in it** by themselves, [as docs/notes.md says](notes.md#saving-them-elsewhere).
- **If this computer breaks, what is in it is gone.** A copy on GitHub is the way to have a second one,
  and [Getting everything back](getting-back.md) the way to use it.
- **You have a Forgejo already?** Choose **On my own server** and connect it. qbs then turns its own
  off and starts no second one. On Windows, a new project's later pushes to yours use the token
  that you gave qbs, with no SSH key.

## Your projects in it

- **A new project** is saved there, as a private repository with `main` and `next`. Like every push that qbs
  makes itself, this first one runs no Git hooks, your own global ones included.
- **A project that is only on this computer** gets a button on its page, **Save it in Forgejo**.
  In a terminal, `qbs save` in its folder does the same, and `qbs save <name>` names the repository.
- **What a worker brings in** goes there within a minute, by itself, while qbs runs. Commits of
  your own are yours to send: `git push` asks for nothing while qbs runs, and the page says how many
  are not there yet, with **Save now**. Git asks `qbs git-credential` for the key, which gives it
  only while Forgejo runs.
- **Where qbs itself signs in,** only the Git settings count that you made for yourself, with
  `git config --global`. One that you made in a single project, such as a proxy or a certificate, has to be there
  too for that. qbs signs in to save a project, to send what a worker made, to get what is new before one starts,
  and to get the rest of a project that you cloned with `--filter`.
- **Large files that Git LFS keeps** go along, from the project's folder on this computer. The page never says
  that a project is saved while one is missing in Forgejo: it says how many, and **Save now** tries again and
  says why one is not taken. When this computer does not have one either, copy `.git/lfs` from the project's
  folder on a computer that has it, then save again. On a Forgejo of your own, its setting `LFS_START_SERVER`
  has to be on.
- **A copy on GitHub** is a switch on the project's page, once GitHub is connected in Setup.
  qbs makes a private repository there, and Forgejo keeps it up to date by itself. Switching it off
  stops that, and GitHub keeps what it has. A repository of that name that is there already is
  taken only when Forgejo has all its branches and tags, since the copy overwrites and deletes.
  Forgejo sends no large files there, and GitHub can refuse a copy without them.
- **When a copy is behind or failed**, the project's page says so, why, and what to do.

## Updates

A newer qbs can bring a newer Forgejo. When it next starts, qbs copies everything that is saved in it,
then updates it. That takes about a minute, and Setup says so meanwhile.

- **An update that fails goes back by itself.** The older Forgejo goes on with everything that was
  saved, and Setup says why. qbs tries again when it starts, from the next day on.
- **The copy stays for a week,** `before.raw` beside `disk.raw` in `~/.qbs/forgejo/data`. Setup
  counts it in what Forgejo takes. To get back what was saved then, quit qbs and give it the name
  `disk.raw`, in place of that file. The newer Forgejo updates it again, this time without a copy. What
  was saved in Forgejo since the update is not in it.
- **Without room for the copy or without internet** there is no update, and nothing changes.

## Using it

- **Turn off** stops it and keeps everything. To delete it for good, turn it off and delete
  `~/.qbs/forgejo`. That deletes every project that is saved nowhere else.

[docs/adr/0007-forgejo.md](adr/0007-forgejo.md) has the reasons.
