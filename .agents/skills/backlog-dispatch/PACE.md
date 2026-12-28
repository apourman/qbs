# Pace a run

Whatever number, model or rule the user gives wins, and is not adjusted.

## How many at once

One number for the whole run, across its lists. Under WSL and Linux, read `nproc`, `cat /proc/loadavg` and
`awk '/MemAvailable/ {print $2/1048576 " GB"}' /proc/meminfo`; elsewhere, the
system's own equal.

- **Start** with half the cores, or one per 1.5 GB of available memory when that
  is fewer, and never less than one. In a project whose build or tests need more memory each,
  count with that.
- **At each Start step**, move the number by one or two at most. Up, to as many
  as there are cores, when a slot was the only thing holding an item back, the
  5-minute load is below the cores and memory allows it. Down, by leaving a freed
  slot empty, when the load is over twice the cores, a session reports tests that
  failed on time alone, or an account limit would reach 80% before it resets at
  the rate it has risen since the run began.
- Write the number to each list's `batch size:` as `6 (picked)`, unless the user
  gave that list one, and say in the
  round's message which it is and why. **Limit** in `.backlog/side-by-side.md`,
  where someone set one, still caps every list together.

## Which model

Fill `model` for every row when the list is written, as `<model>` or
`<model>, <effort>`, from the item's text and a look at the code it names:

- **The cheapest that does it reliably**, Sonnet in Claude Code, for most: a
  clear ask or repro, one area, tests that show whether it works.
- **The next one up**, Opus in Claude Code, when a wrong answer would pass the
  tests: a design still open, security, data that can be lost, code that runs
  concurrently, a change across several features, or a result judged by eye.

A harness may start sessions only on this session's own model or a cheaper one.
When this session runs on less than an item needs, say so in the first message.

**One step up.** An item about to get the outcome failed gets one more try first,
one step up: the next model, or more effort on the strongest. Where the harness
can switch that session without asking, switch it and `tell` it to carry on;
otherwise archive it, clear its cell and start a new one, which resumes from
disk. Write the new model in the row. A usage limit, a board's refusal or
something only the user can supply is not a failure of the model.

## A list that grows

- **The user widens it**, as in "all open ones": add rows as **Fix the lists**
  picks them, and add their words to `asked:` and `goal:`.
- **A goal takes in every item that comes to match**, whoever logged it (**Goals**
  in `SKILL.md`).
- **An item logged by a session on the list, a meeting or the side-by-side check
  joins** any list when it finishes or repairs an item on it. Put it before what it
  blocks. Every other new item goes in the report.
- Name each item that joined in the round's message.
- What **Fix the lists** leaves out stays off, and so does anything only the user
  can do, tagged `live-test` or not.

## Limits

At 80% of the 5-hour or weekly limit, start nothing new and send no `tell`.
Sessions already working go on.

- **It resets within about 6 hours, and the harness lets a turn wait** (**Wait**
  in `SKILL.md`): say when it resets, keep the turn open past that time, read
  the limits again, and run a round. Carry on every session the limit cut off.
- **Otherwise**, **Stop**.

## Awake

At the start of an unattended run, ask the harness to keep the computer awake
until the session goes quiet, where it has a tool for that, such as the desktop
app's `request_keep_awake` with `session_idle`. Ask again when it has run out,
which it does after 12 hours. Where there is no such tool, tell the user to turn
sleep off for the run. Either way, say what still ends it: a closed lid,
choosing Sleep, a restart such as an update's, and quitting the app.

## When a start is refused

A harness may refuse to start sessions on any turn the user did not begin, as
the desktop app does. The user's own turn can start them for as long as it stays
open, so **Wait** keeps it open.

When a start is refused with items left, an unattended run hands each of them to
a subagent, where the harness has them: in a worktree of its own, with the same
brief and model, and `subagent` in the row's session cell. The user cannot open,
steer or answer one, so sessions come first whenever they can start. Where there
are no subagents either, say which items wait for a word from the user.
