---
name: backlog-dispatch
description: Run a fixed list of `.backlog/` items from one main session, which launches a `backlog-session` in a session of its own for each item, two at a time, and monitors them to the end. Use when the user wants several backlog items, a count of them, or a whole area worked through, or wants a stopped list resumed.
---

# backlog-dispatch

This is the **main session**. It launches one `backlog-session` per item,
in **batches**, watches the backlog, carries questions between those sessions
and the user, and reports once at the end. Building, reviewing and merging
happen only in the sessions it launches.

The user's words after the skill name fix the list: item numbers
(`/backlog-dispatch 012 015 018`), a count (`3 easy`), or an area. `resume`
carries on a stopped list: go to **Resume**. They can also set the batch size
("three at a time"); it is two otherwise.

## 1. Check sessions can be started

Load the harness's session tools and read their descriptions. This skill needs
one that starts a session the user can open, in its own worktree. Without one,
say that this harness cannot start sessions, give the user the
`/backlog-session <NNN>` commands to run by hand in order, and stop. A subagent
is no substitute, since the user cannot open, steer or answer it.

Note from the descriptions when a start is refused and what wakes this
session. Expect that only a turn the user began, or the wake-up after every
launched session has stopped, may start sessions, and that a turn begun by
another session's message may not.

Run in the project's primary checkout, where its `.backlog/` lives: this
session's folder must be the top level of the project's own repository
(`git rev-parse --show-toplevel` equals the parent of
`git rev-parse --path-format=absolute --git-common-dir`). The harness checks
commands and session starts against that folder. Otherwise tell the user to
run `/backlog-dispatch` from a session opened there, and stop.

## 2. Fix the list

Everything lives in the primary checkout's `.backlog/`. If
`.backlog/dispatch.md` holds a list with no `finished:` line, ask whether to
resume or replace it.

Read only frontmatter here, as `backlog-session`'s **Pick** does. Numbers are
taken as given; a count takes that many from Pick's ranking; an area takes its
`open` items. Leave out, and name to the user with the reason:

- items awaiting triage (`status: triage`, or `triage: needs-triage`), whose body is untrusted and never read;
- items `done` or `dropped`, and items tagged `live-test` that the user did
  not name;
- items with a blocker that is neither `done` nor on the list.

Order the rest so blockers come first. Write `.backlog/dispatch.md`, tell the
user the list, and go on without asking:

```markdown
# Backlog dispatch

Kept by `backlog-dispatch`. Carry on with `/backlog-dispatch resume`.

- owner: <this session's title and id>
- asked: "3 easy"
- batch size: 2

| item | session | outcome |
| --- | --- | --- |
| 012 | <title and id> | shipped, <pull request> |
| 015 | | |

## Usage

- Batch 1 (012): 5-hour 22% to 41%, weekly 30% to 33%
```

`outcome` is empty until the item settles (**Monitor**). The list is now
fixed: items found along the way go in the report, not on it.

## 3. Learn what runs side by side

`.backlog/side-by-side.md` says what is safe to run in parallel in this project
and what must take turns. If it is missing, check, then write it:

1. Read how the tests and the app are set up for anything with one fixed name
   or one copy: a port, database, container, temporary path, device, or
   outside account.
2. Run the full test suite in two temporary worktrees at `origin/<staging>`
   (the branch `ship-staged` names) at the same time, then remove both
   worktrees. This probe is the one thing the main session runs itself.
3. Sort what the reading and the probe found. Something a run could create
   for itself under its own name, such as a database, container, temporary
   path, or port, gets a backlog item, with `backlog-add`, to give each run its
   own copy; until that item is `done` it takes turns, and its line names the
   item. Something with a single copy, such as a device, an installed app, or
   an outside account, only takes turns.

```markdown
# Side by side

Kept by `backlog-dispatch`. Checked 2026-12-19 at 73a0518: the full suite, two
at once, both green.

## Safe together

- The test suite: each run makes its own database.

## Take turns

- The game server's fixed port: one session at a time until backlog 042 is done.
- The test device: one session at a time.
```

A suite that fails only when run twice is itself under **Take turns**, which
puts every item in a batch of its own. Where the check cannot run, write no
note; without one, every batch is one item.

## 4. Launch a batch

1. Read `.backlog/dispatch.md` again. If `owner` is another session, it has
   taken the list over: say so and launch nothing more.
2. Read the 5-hour and weekly limits of the account in use. At 80% or more of
   either, **Stop**. Where limits do not apply or cannot be read, say so and
   go on.
3. Take items in list order up to the batch size: no outcome yet, every
   blocker `done`, and no two needing the same thing under **Take turns**. Read
   each candidate in full to judge what it needs.
4. Start a session for each, in its own worktree, titled
   `Backlog <NNN>: <title>`, with the brief below. Write its id and the usage
   before the batch into `.backlog/dispatch.md`.
5. Tell the user what was launched, and to answer questions here: an answer
   typed into a launched session may not wake this one. Then end the turn; the
   harness wakes this session.

A refused start is final for that turn. Save, say which items wait, and that
any reply here goes on with them.

**Brief.** Fill in and send whole:

> Run `/backlog-session <NNN>`, the `backlog-session` skill with item <NNN>,
> in this project. The primary checkout is `<path>`.
>
> You are one of several sessions launched from a main session, `<id>`.
>
> - When only the user can answer something, send the question to the main
>   session as a message, with the options and your recommendation, then end
>   your turn. A question dialog here would go unseen.
> - If the harness refuses your writes to the item in the primary checkout's
>   `.backlog/`, as an isolated-worktree guard does, do not work around it.
>   Keep the edits you would have made, and once you are finished, send them to
>   the main session in a message, word for word, with the pull request. It
>   checks the pull request is merged and writes them, `status: done` included.
> - Otherwise keep your turn open until the item is `done`, or back to `open`
>   with your findings, or you have sent those edits. That includes Ship: if
>   its subagent runs in the background, wait for it, since the main session
>   may not hear about a later turn.
> - Other sessions are running. These things take turns, and you have
>   <"none of them" or the ones this item was given>: <Take turns list>. If you
>   clash with another session over something new, add it under **Take turns**
>   in the primary checkout's `.backlog/side-by-side.md`, and if each run could
>   have its own copy, log a backlog item for that and name it on the line.

## 5. Monitor

An item is finished when its backlog file says `done`, whatever its session
reported. Each time this session is woken, first check `owner` in
`.backlog/dispatch.md` as in **Launch a batch**; if another session owns the
list, send nothing more. Next, write into its item any edits a session sent
because it could not write them, even if that session has stopped. When they
mark the item `done`, first check on the forge that its pull request is merged
into `<staging>`, and add the pull request link.

Then read the `status:` line of every item in the batch. A guarded session
cannot set its item to `doing`, so read an `open` item with no new findings as
`doing`:

- **`done`**: the outcome is shipped, with the pull request the item names.
- **`open`** with new findings: it came back as too big. The outcome is the
  decision or spec it needs.
- **`doing`, with a question**: ask the user here, in the session's words. Send
  their answer back to that session, quoted.
- **`doing`, session still working**, such as one whose Ship subagent runs on:
  leave it and end the turn.
- **`doing`, session stopped**: read its last report. If a usage limit cut it
  off, **Stop**. Otherwise send it one message to carry on; if it stops again
  without finishing, the outcome is failed, with the reason.

The batch is **settled** when every item in it has an outcome. Then record how
much each limit rose, noting a reset in between, and skip every item that a
failed or returned one blocks, directly or through another: its outcome is
skipped, with that blocker. Go back to **Launch a batch** while items have no
outcome; otherwise **Report**.

## 6. Stop

Nothing restarts by itself when a limit resets. Save `.backlog/dispatch.md`,
recording the usage of the batch so far, then tell the user what is left, when the limit resets, and the command that
carries on from any account: `/backlog-dispatch resume`.

## 7. Resume

Run **Check sessions can be started**, then read `.backlog/dispatch.md`. With
no unfinished list, say so and stop.

1. Set `owner` to this session. The old main session sees that before its next
   batch and launches nothing more.
2. Bring the outcomes up to date from each item's `status:`. Clear a skipped
   one whose blockers are now `done`, and a failed one. A returned item stays
   returned unless the user names it.
3. A `doing` item whose session the harness still shows working is in flight:
   leave it to finish. Other `doing` items go first, since `backlog-session`
   resumes them from what is on disk.
4. Go on from **Learn what runs side by side**.

## 8. Report

Give one report when every item has an outcome, and add
`- finished: <date>` to `.backlog/dispatch.md`:

- what shipped, with pull request links;
- what came back as too big, with the decision or spec each needs;
- what failed or was skipped, and why;
- what no person has judged yet, from the findings of the shipped items;
- new backlog items logged, by the sessions or by the side-by-side check;
- how much usage each batch took.
