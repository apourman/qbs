# Workers

A worker is an AI agent that builds one thing, such as a backlog item, in a sandbox ([ADR 0005](0005-sandboxes.md)),
on its own copy of the project. The user sees what it did and brings it in, or not.
[docs/workers.md](../workers.md) is the guide for users.

## The promise

**Nothing that an agent wrote runs on the computer unless the user runs it.** Every choice below
follows from that.

Some files of a project start programs by themselves, without anybody building or testing: the settings and hooks of
agents, what an editor runs when it opens a folder, and hooks of Git. `StartsPrograms` in `core/lanes/domain/starting.go`
names them, and what is in the folder of the project that `core.hooksPath` names counts too. The page marks them, and only the user brings in work that changes one.

## How work goes in and comes back

No folder of the project's code is shared with the sandbox. Its history goes in and the work comes back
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
without the hooks that Git takes from its settings since 2.54.

`core/tests/lanes/data/worker_test.go` holds this with a worker that changes all of them.

To Git any folder with a `HEAD`, `objects` and `refs`, or a `HEAD` and a `commondir`, is a repository, also without the
name `.git`, and its settings can name programs, which Git runs when somebody looks there. So `RepositoryRefusal` keeps
work that adds or changes something in such a folder out of the project, and out of the folder to look at, which has no
`.git` of its own. It goes by all the names in the project with the work in it, as Windows compares them, and by what is
on the disk beside them, such as files that Git ignores and the notes, so it also finds one that comes in parts.
`core/tests/lanes/data/repository_test.go` holds this.

### Large files

For a file that Git LFS keeps, the history has a pointer of three lines, and the file is beside it in `.git/lfs/objects`, named
for the SHA-256 of what it holds. qbs moves those files by itself (`core/lanes/data/large.go`, with what [saving](0007-forgejo.md#large-files) needs too in `core/shared/data/large.go`). It never runs the user's
Git LFS, which would run what the project's settings name and ask a server.

- **In:** the files that the start points at and that are in the project's own `.git`, each checked against its name. A worker that goes on
  gets those that it made too, and no other, or it could read any by writing a pointer. In the sandbox
  Git LFS itself puts them where the pointers are, and makes pointers of what the worker adds. `core/sandboxes/data/image.sh` has it ask no
  server, so a file that this computer lacks stays a pointer, and the worker's steps say how many.
- **Out:** a worker writes the pointers and could write any, so a pointer only says what to look for. qbs reads the pointers of the
  one commit and asks the sandbox for the files that the start does not point at. Of the archive that comes, it uses only
  the contents of a file that it asked for, and only when size and SHA-256 are right, up to 4 GB in all. Until the work is
  brought in they stay in `made.git`. Then they go to the project's `.git/lfs/objects`, never in the place of another file.
- **Into the project's folder:** the user's own Git LFS has the files themselves there, and with every filter off Git takes each
  for a change of the user's. So qbs first puts the pointer in the place of a file that the work changes, when it is what its pointer says and
  `.git/lfs` has it too. When the work then does not come in, qbs puts the file back.
- **What is refused:** work with a pointer to a file that is nowhere here and that the project's history never had, since nobody could get it later.
  And work that adds, changes or deletes `.lfsconfig`, which would have the user's Git LFS send files to another server.
- **What was left out:** in the project's folder a new or changed file shows as its pointer until the user runs `git lfs pull`. qbs could write the
  file there, but Git would take it for a change of the user's until their own Git LFS looked at it, and the next work on it would be refused.

## The notes, the skills and qbs

Notes are few and small, and are not run, so their folders are shared ([ADR 0005](0005-sandboxes.md)
has why code is not). `Rooms.Open` gives a sandbox its folders, and makes it anew when it was made with others.
What is inside is in `core/lanes/domain/inside.go`.

- **They are where the qbs inside looks anyway:** `~/qbs-notes/project/`, with a card. So `qbs notes`
  and every skill work unchanged. `FindNotesUseCase` says where they are outside, through the port `FindNotes`.
- **The backlog can only be read.** Who can write an item's file can mark it as done. The qbs inside puts
  a question in a file, a script prints it to the qbs outside ([contract](../../contracts/worker-desk.md)), and `SaveWorkersItemUseCase` decides: no
  status, and only the item that the worker builds or logged, but for text at the end. So numbers are given
  in one place too. No network is needed. `qbs backlog new`, `write` and `add` are the same commands everywhere.
- **Another project's notes** are out of reach. A folder counts when it is really in the project's own, or
  when the card beside its real place names the project, and only under its own name: a link can come with the code,
  also one to the project's hooks. The memories
  that Claude keeps in its own folder stay out: two projects can share one there.
- **What was measured of shared folders:** a link, a device or a permission made inside is a plain file outside, and
  a link made outside cannot be followed inside. What is left is a Git repository, whose settings name
  programs, `.git` or a folder with a `HEAD`. qbs looks for one every few seconds and at the end, and gives it another name.
  A folder that had one before can only be read.
- **What is spoiled can come back.** `Rooms.Open` has the notes feature keep a version of everything, through the
  port `KeepNotes`, and copies what gets none, being too big or in a folder such as `bin`, to `~/.local/share/qbs/lanes-spare/`, up to 1 GB, until the sandbox
  closes. When either fails, or there is more, the worker can only read. The port is not read-only, unlike others
  between features: the version has to come right before the sandbox gets the folders, and changes no note.
- **The kit,** `~/.local/share/qbs/kit/`, holds copies of the skills, helper agents, instructions and the
  Linux qbs, laid out as Claude reads a folder that is added to a project. The originals are not shared: they
  are beside sign-ins and may be links. `Unfit` names the packaged skills that stay out, and `Guide` tells a worker what is different.
- **The qbs for Linux** is this very program on Linux. On Windows it is `qbs-linux-<version>` beside `qbs.exe`, where an
  installer can put it, or else that of the same release, downloaded and checked once.

`core/tests/notes_sandbox_test.go` holds all of this in a real sandbox, on both systems, as its administrator.

## Who does what

| Part | What it does |
| --- | --- |
| `Agent` in `core/lanes/domain/` | An AI that can be a worker: `data/claude.go`, `data/codex.go` and `data/opencode.go`. Another one implements the same methods, is wired in `cli/cmd/qbs/lanes.go`, and says in `first.js` what the user has to know before they sign in. No two have a model of one name, so the model that somebody picks says who works. |
| `Rooms` | The sandboxes of workers: open, put the project in, take the work out, watch, grow, end a command, close. |
| `BacklogDesk` | Answers what a worker asks about the backlog. `app/lanes/presentation/desk.go` is the way in. |
| `Code` | Everything about Git on the computer. |
| `Lanes`, `Shift` | What is kept of each worker, and which ones this process runs, as many at a time as the user chose, first come first served. |
| `core/workflows/` | What a worker means for its backlog item. Lanes return events and change no backlog. They ask only how its items stand, through the port `Backlog`, for the [list](0008-chat.md#working-through-the-backlog) of a chat. |
| `app/lanes/` | `<qbs-worker>` and `<qbs-lane>`, two elements that any page of qbs can hold. |

The [chat of the project](0008-chat.md) starts workers too, and tells one more while it works or
once it ended. Then it carries on its conversation, on a copy of what it had made.

`~/.local/share/qbs/lanes/` holds a folder for each project: its workers, `made.git` and copies.

## The sign-in

The user signs in once to each agent that they want. Setup and, for Claude, the first start run the agent's own command in a sandbox and show its
link. `qbs workers sign-in` runs it on the user's
terminal, which qbs hands over and reads nothing of. The agent keeps its
sign-in in a folder that every sandbox of that agent gets to read, and `core/lanes/data/signins.go` is the only place that
says where. Anthropic's terms do not let qbs handle it, so qbs never opens a file there.

Everything else that Claude keeps, conversations and settings, is in a folder of its own for the workers
of each project. Claude obeys some of its settings whatever it is told, such as an address to send
everything to, so in one folder for all, one project's worker could steer the next one's. Claude finds
the sign-in apart from them by `CLAUDE_SECURESTORAGE_CONFIG_DIR`. That name is in none of its guides.
qbs sets an exact version of Claude, and the test in a real sandbox fails when the name stops working.
Claude is also told to read no settings, hooks, instructions, skills, MCP servers or memory there, since
an earlier worker of the same project may have left some. The kit is added with `--add-dir`, of which it takes no settings or hooks.

**No worker and no chat can write the sign-in.** Claude also obeys what the organisation of an account sets,
[without asking when nobody is at a terminal](https://code.claude.com/docs/en/server-managed-settings#when-you-cant-answer-the-approval-dialog).
A worker that could write the sign-in could put a stranger's there, and every other project's conversations
would go where that says. This was tried with made-up servers: the next Claude did it.

**So one place renews it.** Claude's access runs out after some hours. What renews it
[works once](https://code.claude.com/docs/en/env-vars#variables), and two that use it at a time can end the sign-in, so workers and
chats do not. When Claude says that it is refused, `Claude.renew` starts it for a moment in a sandbox that can write
the sign-in and runs nothing else, where it renews that by itself and uses none of the plan. The agent is then
told to go on, about 5 seconds later. It first forgets what it knew of the folder, since otherwise the new file is missing
there for up to 5 seconds. When that does not help either, the user is asked to sign in. `core/tests/sign_in_sandbox_test.go`
holds all of it with Claude's own command, since none of its guides promises it.

**From the page, the answer goes past qbs.** On a terminal Claude asks for a code from its maker's page. In a
field on qbs's page that code would go through qbs, which Anthropic's terms forbid. But Claude also waits, as on any
computer, for the browser to come back to a port of its own, and that needs no code. So:

1. The sandbox gets 16 ports that this computer's browser reaches at `127.0.0.1`, and no others to give out. So the
   one that Claude takes is one of them.
2. Claude's `BROWSER` is a script that writes down the address it is to open. That is all qbs reads, and it says
   nothing secret: which program asks, where to come back to, and a number to check that by.
3. The user opens it and signs in at Claude's. Their browser brings the answer to that port, which microsandbox
   connects to the sandbox, where a small program hands it on to Claude at `localhost`. Claude checks it and keeps
   the sign-in.

`core/lanes/data/door.go` does that. That Claude opens a `BROWSER` with such an address is in none of its guides either, so
`core/tests/sign_in_sandbox_test.go` holds it, with made-up servers.

**A Console account signs in at Claude's prompt** (`qbs workers sign-in --console`, `/login`). `claude auth login --console`
only creates an API key, which Claude 2.1.283 keeps in `.claude.json` with its settings, so it would go with the sandbox.
The prompt starts without tools, since its sandbox can write the sign-in. It also offers to sign in [without a key](https://code.claude.com/docs/en/authentication#sign-in-without-an-api-key),
as a profile in `ANTHROPIC_CONFIG_DIR`, which qbs sets to the folder of the sign-in. It cannot be driven from the page.
When the profile has run out, a worker says that it cannot write `credentials.lock` there, which qbs takes as a sign-in
to renew. Claude's `auth status` is asked with settings that nothing wrote, so a key that stayed behind does not count.

**What a worker can still do with it** is in [the guide](../workers.md#your-sign-in): read it, and so use it as
the user could. Claude needs it where it works, and
[says itself](https://code.claude.com/docs/en/devcontainer) that a container does not keep it from what runs there. These would
give a worker less, and were turned down:

| Instead | Why not |
| --- | --- |
| A sign-in for each project | Each can do just as much as one for all. The user would sign in again for every project, and once more [whenever one ends](https://code.claude.com/docs/en/authentication#check-when-a-stored-login-ends). |
| Claude's own sandbox for commands, which hides the sign-in from them | A worker is no longer administrator in it, so it cannot install what a project needs. Tried: `sudo` refuses. |
| A token of `claude setup-token`, which reaches less | It is shown to the user and kept by nobody, so qbs would have to keep it and pass it on. It lasts a year. |

## Codex

Codex is run as `codex app-server`, which its maker offers for [use inside other products](https://learn.chatgpt.com/docs/app-server)
and which says more than `codex exec`: the model, the tokens, when the plan has room again, and it takes a message while it works.
OpenAI allows signing in with a ChatGPT plan there for local and open-source programs, and not for commercial or hosted ones.

- **Each agent has sandboxes of its own.** A sandbox holds the sign-in of one agent alone, `/sign-in/<agent>`. Otherwise whatever
  misled one agent could take the user's sign-in to the other. The price is a second sandbox for a project in which both work.
- **Its home is made anew for each worker,** by `codex.sh`, on the sandbox's own disk, since it holds databases and settings that a
  worker could leave for the next one. `auth.json` and `sessions` in it are links: to the sign-in, which it can only read, and
  to the folder that is kept for the project's workers. A conversation carries on from `sessions` alone.
- **It must not renew the sign-in itself.** Tried with 0.180.0: one that cannot write it asks for a new one all the same, gets it,
  fails to keep it, and so has used up what renews it. So a worker's Codex has `CODEX_REFRESH_TOKEN_URL_OVERRIDE`, an address
  at which nobody answers. Its message then has that address in it, by which qbs knows that the sign-in ran out. `Codex.renew`
  has another sandbox renew it, with `account/read`, and the running one takes the new one with its next message.
- **Signing in from the page** goes as with Claude, but Codex waits at port 1455 alone, which has to be free on this computer.
  On a terminal it shows a code to type at its maker's. Before it begins it ends the sign-in that was there, so qbs asks it once more when
  the user gives up.
- **The kit has its form of the instructions,** one file `.codex/AGENTS.md` with the user's own and the guide of the sandbox, and its helper agents.
  The skills are the same files. What the user connected to ChatGPT is turned off.

None of that is promised by a guide of Codex's, so `core/tests/codex_sandbox_test.go` holds it with its own command and made-up servers. qbs sets
an exact version of it with the starting image.

"Sign in with ChatGPT", which OpenAI recommends to such programs instead, was turned down: the program then gets the user's
tokens, keeps and renews them, and qbs never handles a sign-in.

## Free models

OpenCode offers models that need no account, to [its own program alone](https://opencode.ai/docs/console/models/). So qbs runs
`opencode run`, one run for each message, and asks nobody itself.

- **Only two of them,** the ones whose makers, as OpenCode says, keep nothing and do not learn from what they get. A setting names the same
  one for what OpenCode asks beside the work, and allows no other provider. The project's own settings, which would win over that, are not read, so its `AGENTS.md`
  is named there. `core/tests/opencode_sandbox_test.go` holds that nothing else is asked.
- **The user allows them for each project,** in a file of its own, `free-models.json`. A worker that ends writes what it learned in the
  project's `lane.json`, and could bring back there what the user had just turned off. The yes is a made-up word that has to stand in the project's Git folder too,
  so another project that comes to its place does not have it. `notAllowed` is asked when a worker is wanted and again
  when it begins, since the chat can name any model.
- **Nobody signs in,** so `OpenCode` is an `Agent` and no `SignInAgent`, and its sandboxes have no sign-in.
- **A conversation is kept as a file,** with `opencode export`, and brought back with `opencode import` in the folder of the copy. OpenCode itself keeps
  it in a database. That is done after each turn, also one that was ended, and again before the next worker's home is made, for a qbs that was killed.

## What a sandbox cannot check

qbs does not try to detect it. Each worker ends with a report, `~/report.json`, and that says what
it could not build, test or run, and what of the project no worker can.

- **While something is left, the item is not done.** Only the user's own click on "I checked it"
  changes that. `UpdateItemUseCase` of the backlog holds it for every way in: it cannot be made without
  an `AskLane`, which it asks before it marks an item as done, and it refuses while a worker is at the
  item too, also when that worker is [another qbs's](#two-qbs-beside-each-other). Nor does a new worker take over work that is in the project unchecked. Whoever edits
  the item's file by hand is the user, and stays free to: a worker can only read it. No report, one that cannot be read, or a disk that was full counts as something left,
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

## Work that is interrupted

A worker or a chat that the end of qbs or a used-up plan ends is not over: it has a `Trouble` with the
help `carry-on`, and its item stays `doing`. `CarryOnUseCase` in `core/workflows/` has all of a lane go on.
Nothing goes on by itself, since that would spend the user's plan unasked.

- **When qbs closes,** `Shift.Close` ends the workers with the cause `ErrClosing`, which tells it from the
  user's own stop, and what they made is saved as after any end.
- **When qbs is killed,** nothing is saved. At the next start `TidyLanesUseCase` stops the sandbox that a
  worker's file names, starts it again without the agent, takes the work out and stops it. No worker or chat
  gets a sandbox before that is over. Until then a page shows such a worker as interrupted and writes
  nothing. **Leave it** writes it then, so that the notice does not come back.
- **A sandbox with work that is not saved is never cleared** unless the user says so. A worker's file names
  its sandbox for as long as that is so, whatever failed: after a kill, a stop, a closing or an ordinary end.
  `Shift` gives no other worker or check that sandbox, since the copy that goes in would take the work's
  place. The worker itself saves the work before it gets a new copy, and every start of qbs tries again. Its
  earlier work cannot be brought in meanwhile.
  Tidying keeps it also when the project's folder is gone. Only clearing the lane, removing the project and
  `qbs sandboxes remove` delete it.
- **When the plan is used up,** Claude says so with a `rate_limit_event` whose status is `rejected`, or with
  the error `rate_limit` on what it says in its own name, and the turn then ends with an error. The guides of
  the two libraries differ in the other fields, so qbs reads only the status and `resetsAt`.
- **A silent worker** is one of which `Heard` heard nothing for three minutes. The chat is told once, and
  again after twice as long each time, since a long build is silent too. It is told of workers that the user
  started as well.
- **A command that hangs** is found by a mark in the environment of the agent, which all that it starts has
  too. What was started by something with the mark is ended, and the agent goes on with a command that failed.

## Two qbs beside each other

Which workers run is known only to the qbs that runs them. So each qbs holds a lock on a file of its own
for each folder of projects that it serves, in `~/.local/share/qbs/lanes-held/`, and a crash releases it.
While another one holds such a lock, a qbs leaves that folder's workers and their sandboxes alone when it
starts, and a chat too that owes an answer, shows every
worker there that it does not run itself as at work, and has none of them told or started anew. Nor does it clear their sandboxes. Its pages
say so. That goes both ways, and a qbs that is updated lets go before its successor starts. A qbs that started
beside another saves what that one left only when it starts again.

## The sandbox is kept

A project's sandbox stops after a worker and serves the next one, on a fresh branch, with the tools
that were fetched. Two workers at once have one each. It gets 16 GB more disk when less than 4 are
free, and 2 GB more memory when an eighth is left, up to what the user chose. Clearing it, or removing
the project from qbs, deletes it. What workers made stays in `made.git`.
