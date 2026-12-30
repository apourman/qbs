# Learn what runs side by side

`<backlog>/side-by-side.md` says what is safe to run in parallel in this project
and what must take turns. `<backlog>` stands for the folder that
`qbs notes backlog` prints. Check, then write it:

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

- At most 6 sessions at once, across every dispatch list. <Only where the user
  or something with few copies sets one; otherwise leave **Limit** out, and
  `PACE.md` picks the number.>
```

A suite that fails only when run twice is itself under **Take turns**, which
every item then needs. Where the check cannot run, write no note; the project
then runs one item at a time.
