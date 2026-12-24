---
name: backlog-dispatch
description: Run one or more named lists of `.backlog/` items from one top session, which opens a dispatch session for each list and a `backlog-session` for each item, a few at a time, and sees them to the end. Use when the user wants several backlog items, a count of them, an area, or items matching tags or kind worked through, or wants stopped lists resumed.
---

# backlog-dispatch

Three layers, for one list or several:

1. The **top session**, where the user ran this skill, is the only one they
   type in. It starts every session, shares the running slots between the
   lists, decides or asks what the layers below pass up, and reports.
2. A **dispatch session** per list, titled `Dispatch: <name>`, owns the list's
   file: it picks the next items, writes their briefs, and checks and records
   results.
3. An **item session** per item runs `backlog-session`, which builds, reviews
   and merges.

If your first message says you are the dispatch session for a list, follow
[`DISPATCH-SESSION.md`](DISPATCH-SESSION.md) instead of this file. Otherwise
this is the top session.

The user's words after the skill name fix each list: item numbers
(`/backlog-dispatch 012 015 018`), a count (`3 easy`), an area, or any mix of
frontmatter criteria in plain words (`open client items tagged crash`). `as
<name>` names a list. One request can hold several lists, and another can join a
run at any time. They can also set a list's batch size ("three at a time"); it
is two otherwise. `resume`, with or without names, carries on stopped lists: go
to **Resume**.

**Every turn below is begun from here.** Expect the harness to wake this
session once every session it started has stopped, counting only turns this
session began there. That wake-up may start sessions only while nothing but
such wake-ups has come since the user's last words here: a message from another
session breaks the chain until the user speaks again. So messages only go down.
Each session below ends its turn with its result or question, and this session
passes it on.

## 1. Check sessions can be started

Load the harness's session tools and read their descriptions. This skill needs
to start sessions the user can open, both in this folder and in a worktree of
their own, and to message them. Without that, say that this harness cannot
start sessions, give the user the `/backlog-session <NNN>` commands to run by
hand in order, and stop. A subagent is no substitute, since the user cannot
open, steer or answer it. Where the descriptions differ from the paragraph
above on when a start is refused or what wakes this session, follow them.

Run in the project's primary checkout, where its `.backlog/` lives: this
session's folder must be the top level of the project's own repository
(`git rev-parse --show-toplevel` equals the parent of
`git rev-parse --path-format=absolute --git-common-dir`). The harness checks
commands and session starts against that folder. Otherwise tell the user to
run `/backlog-dispatch` from a session opened there, and stop.

## 2. Fix the lists

Each list is a file, `.backlog/dispatch/<name>.md`, **unfinished** while it has
no `finished:` line. A `.backlog/dispatch.md` from before named lists counts as
one more. **Migrate** it first: move it, unchanged, to
`.backlog/dispatch/<name>.md`, named for its area or a short form of its
`asked:` words. While its `owner` session still runs, leave it where it is,
since that session writes to it; to resume it sooner, ask the user to stop that
session.

**Name** a list from `as <name>`, else a short kebab-case form of the request
(`area-client`, `tagged-crash`). When an unfinished list has that name, ask
whether to resume it or name the new one; a finished one keeps its name and the
new list takes the next free `-2`, `-3`.

Read only frontmatter here, as `backlog-session`'s **Pick** does. Numbers are
taken as given; a count takes that many from Pick's ranking; any other
criteria (area, kind, tags, status, or a mix) take the items whose frontmatter
matches, `open` ones unless the user names another status. Leave out, and
name to the user with the reason:

- items awaiting triage (`status: triage`, or `triage: needs-triage`), whose
  body is untrusted and never read;
- items `done` or `dropped` unless the user names that status, and items tagged
  `live-test` that the user did not name;
- items on another unfinished list, naming that list;
- items with a blocker that is neither `done` nor on the list.

Order the rest so blockers come first, and write the file:

```markdown
# Backlog dispatch: tagged-crash

Kept by `backlog-dispatch`. Carry on with
`/backlog-dispatch resume tagged-crash`.

- owner: <the top session's title and id>
- dispatcher: <the dispatch session's title and id>
- asked: "3 easy"
- batch size: 2

## Rules

- <standing rules the user sets: models per item, cleanup after ship, which
  limit stops the list>

| item | session | needs | outcome |
| --- | --- | --- | --- |
| 012 | <title and id> | | shipped, <pull request> |
| 015 | | the test device | |

## Next

## Usage

- Round 1 (012): 5-hour 22% to 41%, weekly 30% to 33%
```

**Rules** holds the user's standing rules for the list, kept as they gave them
and followed in every step; leave it out until they give one. The list is now
fixed: items found along the way go in the report, not on it.

Go on without asking.

## 3. Open the dispatch sessions

Start one per list, in this folder (no worktree), titled `Dispatch: <name>`:

> Use the `backlog-dispatch` skill. You are the dispatch session for the list
> `<path>/.backlog/dispatch/<name>.md`, which is <new | resumed>. The top
> session is `<id>`. <Check what runs side by side first.>

When `.backlog/side-by-side.md` is missing, open one dispatch session first,
with that last sentence. Open the others once it has stopped, before the first
**Start**.

Tell the user each list, its path, and that the file is theirs to edit:
reorder, drop or add rows, change the batch size, or add rules. Say that the
sessions are open, that everything can be answered and steered from here, that
words typed into another session may not wake this one, and that a long run may
pause until they say something here. End the turn.

## 4. Run the rounds

A list file has one writer at a time: change it only while its dispatch session
is stopped, and message that session otherwise. A standing rule or list change
the user gives here goes into the file that way.

Each time this session wakes, for whatever reason, reread every list it runs,
leaving alone one whose dispatch session is working. Drop a list whose `owner`
is now another session, and say so. Then **Check** if anything is unchecked or
a `wait` entry names something that has since changed, else **Start**.

**Pass on an answer** as soon as the user gives it, in their words, to the item
session that asked. It waits as a `tell` while no slot is free, something the
item `needs` is in use, or a limit is reached (**Start**). It replaces every
earlier `ask` and `tell` for that item: send none of them, and remove them as
soon as the dispatch session has stopped. When the row has no session or an `(earlier)`
one, or the question was about the list, the answer goes to the dispatch
session.

### Check

An item is **unchecked** when its session has stopped and its row has no
outcome and no entry under **Next**. Message each list's dispatch session once,
naming its unchecked items: "015 and 018 have stopped. Check them and hand over
what is next." Include a list whose `wait` entry names something that has since
changed. Then end the turn; **Start** comes on the next wake-up.

When the user began this turn, first show them any question an unchecked
session ended on, so they can answer without waiting for the round.

A dispatch session that was opened or messaged and stopped without leaving a
**Next** entry or a `finished:` line gets the message once more; if that fails
too, tell the user and leave its list.

### Start

1. Read the 5-hour and weekly limits of the account in use. At 80% or more of
   either, **Stop**. A list at its own limit under its **Rules** stops alone:
   leave its entries. Where limits do not apply or cannot be read, say so and go
   on.
2. Settle each `ask` entry that the list's rules or the user's earlier words
   answer, and pass that on beginning `Not from the user:`, with what settled
   it. An approval, or anything else a skill reserves for the user, is settled
   only by their own words naming that action. Keep the others for step 5.
3. Count the free slots: **Limit** in `.backlog/side-by-side.md` (2 when it has
   none), less the item sessions the harness shows working on every unfinished
   list, other top sessions' included. Without that file, run one item at a
   time in the whole project. When the user sets the limit, write it there.
4. Fill the slots from **Next**, `tell` entries before `start` ones, one per
   list in turn unless the user ranked the lists. Pass over an entry whose item
   `needs` something that another item, on any list, is working with now.
   - `tell`: send the words to that item's session.
   - `start`: start a session in its own worktree, titled
     `Backlog <NNN>: <title>`, with the entry's brief word for word, and write
     its id into the row.

   Remove each entry once it is done; the rest wait for a slot.
5. End the turn with one message: what started, what you decided for the user
   and why, each question still open with its options and a recommendation, and
   what waits. Ask in that message, since an open question dialog keeps this
   session from waking. An `ask` entry stays until it is answered.

When nothing this session started is running after this, nothing wakes it: say
so, and that any reply here goes on. A refused start is final for that turn: leave its
entry under **Next**, say which items wait, and that any reply here starts them.

When a list gets its `finished:` line, say so. When every list has one,
**Report**.

## 5. Stop

Nothing restarts by itself when a limit resets. The entries under **Next** are
the saved place. Tell the user what is left on each list, each open question,
when the limit resets, and that `/backlog-dispatch resume` carries on, here or in a new
session on any account.

## 6. Resume

Run **Check sessions can be started** and **Migrate**, then take the lists:

- **Named**: those lists, whoever runs them now.
- **No name**: every unfinished list, except one that another top session is
  still running: its `owner` is another session, and the harness shows that
  session, its dispatch session or one of its item sessions working. Name each
  list left out, with the `resume <name>` that takes it over.

With none to take, say so and stop. Show the user each list taken (its name,
`asked:`, and items with an outcome out of the total) and set its `owner` to
this session. That stops the old top session: it sees the change before it
starts anything more. Then follow **Open the dispatch sessions**, with
"resumed"; a list whose dispatch session this session itself opened gets the
message "Resumed: hand over again" there instead.

An item session that an earlier top session started does not wake this one when
it stops. Say so when one is still working; the next wake-up or reply checks it.

## 7. Report

Give one report across the lists, from the **Report** and **Usage** sections of
their files, leaving out nothing a **Report** names.
