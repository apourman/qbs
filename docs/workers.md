# Workers

A worker is Claude, [Codex](#codex-as-a-worker) or a [free model](#free-models), in a [sandbox](sandboxes.md) of its own. You give it an item of a project's
backlog, it builds that on its own copy of the project, and you decide what happens with the
result. The project's [chat](chat.md) starts workers too, and decides that for you. Of your files a worker
sees only what [it works with](#what-it-has-to-work-with), and nothing of your network or another project.

## Before the first one

1. **Setup** in qbs makes sandboxes ready.
2. **Sign in to Claude** there opens Claude's own page in your browser, once for every project. In a
   terminal, `qbs workers sign-in` does the same. Both run Claude's own command, and qbs does not see
   your password, code or key. [A worker can use the sign-in](#your-sign-in). Both need a Claude plan; for a
   Console account see [below](#with-a-console-account).

[The first start](workshop.md#the-first-start) has both.

## With a Console account

A [Claude Console](https://platform.claude.com) account pays for what you use instead of a plan. Run
`qbs workers sign-in --console` in a terminal. It opens Claude's own program in a sandbox: choose **Anthropic
Console account**, then **Sign in with your Console account**, open the address it shows, paste the code back, and
press Ctrl+C twice when it says that you are signed in. Signing in this way signs out a plan. A sign-in with a plan
goes before a Console account, so signing in with your plan again puts the plan back in use.

The page has no button for it: Claude's command for signing in from there only creates an API key for a Console
account, which it keeps where no worker gets it. For the same reason these do not work:

- **An API key,** whether Claude creates it (**Create an API key** at the same prompt) or you have one. Claude has no
  prompt that keeps a key you type where workers find it, and qbs would have to hold the key itself, which it never does.
  So an organization that turned off signing in without a key cannot use its Console account with qbs.
- **Amazon Bedrock, Google Cloud, Microsoft Foundry** and other providers. Claude keeps their setup with its
  settings, and qbs reads none of those.

Claude [keeps this sign-in as a profile](https://code.claude.com/docs/en/authentication#sign-in-without-an-api-key),
which qbs has it put beside the sign-in of a plan. When it runs out, a worker may stand still for some minutes
before it is renewed.

## Giving it an item

Open an item and press **Give it to a worker**. It starts from the staging branch of the project,
`next`, as your code server has it, or from the project's own branch when there is no `next`. So the
project needs a Git repository with at least one commit. Files that Git ignores do not come along,
and of [large files](#large-files) those that this computer has.

Beside the button you pick who builds it: Claude with its usual model, or one of its models, Codex's or the free ones. In the
[chat](chat.md) you say it, or the chat picks one.

The item shows what the worker does while it does it, with the model and the tokens that its agent says. You can close the page.

## Codex as a worker

Codex is OpenAI's agent. You do not need it: it only gives you more workers to choose from, with a plan of its own.
The chats stay Claude.

1. In **Setup**, under Who works for you, press **Sign in to Codex**. Codex's own command opens OpenAI's page,
   and qbs does not see your password, code or key. You need a ChatGPT plan with Codex, such as Plus or Pro.
2. Pick a Codex model beside **Give it to a worker**, or tell the chat to give work to Codex. The chat also does that by itself to spread
   several workers at once, and when Claude failed at something or its plan is nearly used up.

- **It does what any worker does,** with the same notes, skills and rules, and its work comes in the same way. Your
  instructions and helper agents for it come from `~/.codex/` (`AGENTS.md`, `agents/`). Your own sign-in and settings there are not used.
- **It remembers nothing of the project,** and gets no tools for what you connected to ChatGPT, such as your mail.
- **Its sandboxes are its own,** so no Claude worker can read the sign-in to Codex, and no Codex worker the one to Claude.
  That takes 1.7 GB of disk or more for each project in which Codex works.
- **Signing in needs port 1455** of this computer, since OpenAI's page comes back to no other. qbs says when another program
  has it, such as a sign-in to Codex that is open elsewhere. `qbs workers sign-in codex` needs no port: it shows a code to
  type on OpenAI's page. Allow that first in ChatGPT's settings, under Security.
- **OpenAI may learn** from what a personal ChatGPT plan sends, your project's code included, until you turn that off
  in ChatGPT's settings.

OpenAI allows this for a free and open program on your own computer, with your own plan. It does not for one that is sold or
runs on a server for others.

## Free models

Two models work without a sign-in or a cost, through the program OpenCode: Hy4 Flash and DeepSeek V4.1 Flash. They are
weaker than Claude and good for small, clear changes. Each can be gone one day, and a worker then says that it stopped, and why.

**They are off until you allow them for a project,** on its page, under Workers. What such a worker reads and writes, such as the
project's code, its notes and your instructions for agents, goes to OpenCode, which may use it to improve its services, and to whoever
runs the model, who by [OpenCode's word](https://opencode.ai/docs/console/models/#privacy) keeps nothing. qbs offers no other free
model, since most of their makers may learn from what they get. Leave them off for work that is private or not yours.

- **Off is off at once:** a free worker that is at work then ends, and what it made is kept. The chat cannot turn them on.
- **It does what any worker does,** in a sandbox that has no sign-in of yours at all. Your instructions for it come from
  `~/.config/opencode/AGENTS.md`, and it can read those for Claude and Codex too. It gets your skills. The project's own settings for OpenCode,
  such as another model or a helper agent, do not count, since they could send the work elsewhere.
- **It hears a message once it has done what it was at,** and not in the middle of it.

## When a worker asks

A worker that needs a decision of yours asks, and ends its turn to wait. Its question goes to the project's
[chat](chat.md#a-workers-question), also when you gave the worker its item yourself. The lane and the item show that it
waits and what it asks. The answer has it carry on from where it was. A worker that waits takes no memory and no place
from the others, and its question is still there after a restart. **Stop** ends the wait, and keeps what it made.

## Stopping and carrying on

**Stop** ends a worker within seconds, and **Stop all** in the workshop ends everything that runs. What it had made
is kept, and **Carry on** has it go on from there, also after it failed.

When qbs was closed, updated or ended by a crash while a worker was at it, or the limit of your plan was
reached, the worker is **Interrupted**. Its lane says so, and until when the plan is used up. **Carry on**
there has everything in the lane go on at once, and **Leave it** has nothing wait for that any more. An
item stays in progress meanwhile, and **Leave it** opens one again for which the worker had made nothing.
After a crash, qbs saves what the worker had made when you start it again.

When two qbs run on one folder, both say so. Each shows the other's workers as at work, and only the one
that runs a worker can stop it. The other clears nothing of that project meanwhile, and cannot end a free worker
of the first.

When work cannot be saved, such as without free memory, it stays in its sandbox, and the worker says so.
No other worker gets that sandbox. **Carry on** saves the work before it goes on, and qbs tries again each
time it starts. Until then its earlier work cannot be brought into the project. **Clear it** on the project's page, or removing the project from qbs, loses that work.

When nothing is heard of a worker for three minutes, the project's chat is told. It ends the command that
hangs, stops the worker, or leaves it when it is only slow.

## What it has to work with

| | A worker can |
| --- | --- |
| The project's code | change its own copy |
| Specs, research and artifacts | read and write them, as you can |
| The backlog | read it, log items, add to any item, and rewrite the one it builds and, until it ends, those it logged |
| What Claude remembers of the project | read and write it, once it is [with the project's notes](claude-memories.md) |
| Your skills, your helper agents and instructions for Claude, and qbs | read and use them |

- **It cannot finish an item** or change its status in any other way. That is qbs's and yours. It writes with
  `qbs backlog new <title>`, `write <number> <file>` and `add <number> <file>`, which work in your terminal too.
- **What the chat runs to check work** has the same notes.
- **What it spoils can come back.** qbs keeps [a version of every note](adr/0004-note-versions.md) before a
  worker starts. A file that gets none, such as a large picture, comes back by itself when the worker
  deletes it, and lies beside the new one when it was changed, also when you did that yourself meanwhile. Without versions, such as without Git,
  a worker can only read the notes.
- **Links in the notes lead nowhere** for it. A folder of notes that is itself a link out of the project counts only when the card beside its
  end names this project. The worker's steps say when it did not get one.
- **A Git repository among the notes** makes that folder one that it can only read. One that it makes there
  gets the name `was-git`, as does a file called `HEAD`, since Git on your computer would run what its settings say.
- **Skills** come from where agents on your computer have them, `~/.claude/skills/` among those, and from your catalog.
  Helper agents and instructions come from `~/.claude/` (`agents/`, `rules/`, `CLAUDE.md`).
  Hidden files, and links in a skill, stay out. So do your settings, hooks and servers for Claude.
- **On Windows,** qbs fetches the qbs for Linux of its own version once, when the first worker starts.

A shared file lags for up to five seconds: what you change in a note just now, a worker may still see as it was.

These packaged skills do not fit a sandbox, so no worker has them:

| Skill | Why |
| --- | --- |
| `backlog-dispatch` | It starts sessions of the Claude app on the user's computer and leads them. |
| `backlog-session` | It ships its work to the code server. A worker leaves that to qbs, which takes what it changed. |
| `concept-artist` | It needs a program that makes pictures or the user's browser, and the user's word on each picture. |
| `grilling` | It asks the user one question after another, and a worker has to end its turn for each. |
| `handoff` | It leaves its page in the computer's folder for temporary files. A worker's report does that work. |
| `improve-codebase-architecture` | It opens a page on the user's screen and has them choose, one question after another. |
| `new-project` | It makes folders on the user's computer and a repository on the code server. |
| `ship-staged` | It pushes and merges on the code server, where a worker is not signed in. |
| `triage` | It changes issues on the code server and decides on items, which is the user's part. |

`3d-asset-pipeline` works without a graphics card, and slower.

## Your sign-in

You sign in once, and Claude uses that in every sandbox of its own. Claude has no way to keep it from what runs beside it
there, and neither has Codex. So a worker that a web page or a file talked into something bad could:

- read the sign-in and send it to somebody, who can then use it too, until you end it,
- renew it for them, which ends yours, so that you have to sign in again,
- use up your plan,
- read your name and email address, and
- reach what you connected to your Claude or ChatGPT account, such as your mail, and your sessions of Claude Code or Codex in the cloud.

It cannot change or delete the sign-in, and it cannot read the conversations of your other projects.

If you think that happened, end it: on claude.ai, in Settings under Account, log Claude Code out. For a
[Console account](#with-a-console-account), end its sessions and look for API keys you did not make at platform.claude.com, or ask its admin. Then run
**Sign in again** in Setup, or `qbs workers sign-in --console`. For Codex that alone is enough: its command ends the earlier sign-in first, also when you
then cancel. To give workers less, take off what you connected to your Claude account and do not need.

Every few hours the sign-in has to be renewed. Claude does that by itself, and a worker or a chat then
stands still for a few seconds. It says so, and so it does when you have to sign in again.

## What it made

- **What it changed** lists every file. Open one to see the change.
- **Bring it into the project** adds the work to the staging branch on your computer, as one step in
  its history. That step sends nothing. In a project saved in the Forgejo that qbs works with,
  [its own](forgejo.md) or yours, qbs then sends the branch there by itself, within a minute, while
  it runs. When newer work, changes that you did not commit yet or files that Git ignores are in the
  way, nothing happens and qbs names the files. Nor does it when the work makes a folder of notes or
  `.claude` a link, or adds or changes `.claude/settings.local.json`, since either can lead qbs to any
  folder.
- **Files that start programs by themselves,** such as the settings and hooks of an agent, the tasks and settings of an
  editor or a Git hook, are marked **starts by itself**. The chat cannot bring in work that changes one. You can, with the
  button, so read the file first.
- **Work with a Git repository in it** neither comes in nor is copied to a folder. To Git that is any folder with a
  `HEAD`, `objects` and `refs`, or a `HEAD` and a `commondir`, and what its settings say would run on your computer. One
  that your project had before holds up nothing, unless the work changes something in it.
- **The item** then says at its end what was done, what is left for you to check and what only you can judge.
- **Put a copy in a folder** gives you the files to look at or try first.
- **Give it to a worker again** starts anew, and leaves the earlier work behind.

## Large files

For a project that keeps its pictures, models or sounds with Git LFS:

- **A worker gets those that are on this computer,** in the project's `.git/lfs`. In the place of any other it finds a small
  text file, as you do before you fetch it, and its steps say how many. qbs asks no server for them. To get
  them, run `git lfs pull` in the project's folder first.
- **What it adds or changes comes back** with its work, and into the project's `.git/lfs` when you bring that in, up to
  4 GB at a time. In the project's folder it shows as a small text file until you run `git lfs pull` there, for
  which Git LFS has to be on this computer. **Put a copy in a folder** has the files themselves, but for those that this
  computer lacks.
- **Work does not come in** when a large file of it is missing, since nobody could get that later. Nor does it when it
  changes `.lfsconfig`, which says to which server Git LFS sends the project's files.
- **With the Git setting `lfs.storage`,** which has Git LFS keep files outside the project's `.git`, a worker
  gets none of them, and work that adds, changes or deletes one does not come in.
- **Saving the project in a Forgejo** [sends them too](forgejo.md#your-projects-in-it).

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
It is kept for the project's next worker, with the tools it fetched, and takes 1.7 GB of disk or more. When its notes are moved, it is made anew.
**Clear it** on the project's page deletes it, and the smaller one of the chat, which takes 1 GB of
memory while it is open and 1.7 GB of disk. So does removing the project from qbs.
What Claude kept for the project's workers goes too, so the chat cannot send earlier work back to them.

Three workers work at once, of all projects together, unless you choose another number at the top of the
workshop. The next ones wait their turn, and so does a worker that this computer has no free memory for. A
worker that waits or has ended takes no memory.
