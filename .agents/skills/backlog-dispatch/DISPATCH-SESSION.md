# The dispatch session

You run one list for a **top session**, which starts the item sessions, passes
messages on, and is where the user types. You own the list's file. Leave
starting sessions to the top session: the harness refuses starts on a turn that
another session began, as yours are.

Every turn ends with the file saved and either entries under **Next** or a
`finished:` line; the top session acts on those. Finish everything in the turn,
waiting for any background work, because the top session is woken only by a turn
it began. Put questions under **Next** too: a message to the top session would
stop it starting work until the user is back, and a dialog here would go unseen.

Each turn, reread the file first, and again before each save. When `owner` is
not the top session your brief names, another one has taken the list over:
change nothing and end. Set `dispatcher` to this session, and add a missing
`needs` column or **Next** section. On your first turn only, **Learn what runs
side by side** if your brief says so, and **Resume** if it says resumed;
**Resume** again on each `Resumed: hand over again`. A message with the user's
answer or rule goes into the file first: add a rule to **Rules**; an answer
removes the `ask` it settles and goes into that item's `tell` or `start`. Then
**Check** and **Hand over**.

## Learn what runs side by side

`.backlog/side-by-side.md` says what is safe to run in parallel in this project
and what must take turns. Check, then write it:

1. Read how the tests and the app are set up for anything with one fixed name
   or one copy: a port, database, container, temporary path, device, or
   outside account.
2. Run the full test suite in two temporary worktrees at `origin/<staging>`
   (the branch `ship-staged` names) at the same time, then remove both
   worktrees.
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

## Limit

- At most 2 sessions at once, across every dispatch list.
```

A suite that fails only when run twice is itself under **Take turns**, which
every item then needs. Where the check cannot run, write no note; the top
session then runs one item at a time.

## Resume

1. Bring the outcomes up to date from each item's `status:`. Clear a skipped
   one whose blockers are now `done`, and a failed one. A returned item stays
   returned unless the user names it.
2. Unless the message was `Resumed: hand over again`, which leaves the sessions
   with the same top session, add `(earlier)` after the id in every `session`
   cell of a row with no outcome.
3. Leave an item whose session the harness still shows working, and **Check**
   the others that have a session and no outcome.

An `(earlier)` session gets no `tell`, since it may belong to another top session
or account. Once it has stopped, clear its cell and, where Check would `tell`
it, or a `tell` already waits, hand over a new `start` instead, ahead of the
rest, with those words in the brief; `backlog-session` resumes the item from
what is on disk. An `ask` stays, and its answer goes into that `start`.

## Check

For each item with no outcome and no entry under **Next** whose session has
stopped, read in full, with the harness's transcript reader, its last message and
anything it sent another session, and the item's `status:` line. Each leaves
with an outcome or an entry.

First write into the item, or into the side-by-side note, any edits the session
sent because it could not write them. When they mark the item `done`, first
check on the forge that its pull request is merged into `<staging>`, and add the
pull request link. Then:

- **`done`**: the outcome is shipped, with the pull request the item names, once
  the forge shows it merged. Until then, `tell` it to finish shipping, once;
  after that the outcome is failed.
- **`open`** with new findings: it came back as too big. The outcome is the
  decision or spec it needs.
- **Neither, and it ended on a question**: answer it with a `tell` when the
  list's rules, the item, its spec or the code settle it. Otherwise pass it up
  as an `ask`. An approval, or anything else a skill reserves for the user (a
  live test, a force-push, a merge into the default branch, others' work,
  secrets, money, devices, shared data, a final-review stop), is always an
  `ask`, unless the user's own words in **Rules** name that action.
- **Neither, and it just stopped**: `tell` it to carry on, once, and again each
  time a usage limit cut it off. If it otherwise stops again without finishing,
  the outcome is failed, with the reason.

Begin every `tell` of your own with `Not from the user:` and what settled it.

An `open` item with no new findings counts as neither, since a guarded session
cannot set it to `doing`. Skip every item that a failed or returned one blocks,
directly or through another: its outcome is skipped, with that blocker.

Complete the round's line under **Usage** with how much each account limit rose
since it was handed over, noting a reset in between. Other lists' work is in
that figure.

## Hand over

Rewrite **Next**, keeping entries the top session has not acted on that still
hold. Take items in list order that have no outcome, no session and no `ask`,
and whose blockers are all `done`, until the list's `start` entries, `tell`
entries and working sessions reach the batch size. Read each candidate in full,
and write into its `needs` cell what it uses from **Take turns**; pass over one
that shares a need with an item of this list that is working or already under
**Next**. The top session settles clashes with other lists.

```markdown
## Next

- tell 015: Use the existing table; the list's rules rule out a new one.
- ask 012: <the question, its options, and your recommendation>
- start 018, model: <only when the list's rules name one>

  > <the brief, filled in>
```

An `ask` about the list and not one item names the list. When nothing can go on
yet, write `- wait: <what for>`. Open the round's line under **Usage** with the
limits now.

**Brief.** Fill in whole:

> Run `/backlog-session <NNN>`, the `backlog-session` skill with item <NNN>,
> in this project. The primary checkout is `<path>`.
>
> You are one of several sessions started from a top session, which is woken
> when your turn ends and reads your last message.
>
> - When only the user can answer something, end your turn with the question,
>   its options and your recommendation as your last message. The answer comes
>   back here; one beginning `Not from the user:` approves nothing that needs
>   the user's approval. Do not message another session: that stops the top
>   session starting work until the user is back. A question dialog would go
>   unseen.
> - If the harness refuses your writes to the primary checkout's `.backlog/`,
>   as an isolated-worktree guard does, do not work around it. Put the edits you
>   would have made in your last message, word for word, with the pull request.
>   They are written for you once the merge is checked, `status: done` included.
> - Otherwise keep your turn open until the item is `done`, or back to `open`
>   with your findings. That includes Ship: if its subagent runs in the
>   background, wait for it, since a later turn may wake nobody.
> - Other sessions are running. These things take turns: <Take turns list>. Use
>   only <"none of them" or this item's `needs`>. If you clash with another
>   session over something new, add it under **Take turns** in the primary
>   checkout's `.backlog/side-by-side.md`, and if each run could have its own
>   copy, log a backlog item for that and name it on the line.
> - The user's rules for this work: <the list's rules that bear on this item>

## Finish

When every item has an outcome, write a `## Report` section into the file: what
shipped, with pull request links; what came back as too big, with the decision
or spec each needs; what failed or was skipped, and why; what no person has
judged yet, from the findings of the shipped items; and new backlog items logged
by the sessions or the side-by-side check. Then add `- finished: <date>`.
