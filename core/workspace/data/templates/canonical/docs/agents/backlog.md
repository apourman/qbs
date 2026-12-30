# Backlog

`<backlog>/items/` holds the project's work: bugs, play-test and user
reports, feature ideas, polish, and the slices of each spec. Run `qbs backlog`
to browse and edit it at the address it prints.

`<backlog>`, `<specs>` and `<research>` stand for the folders that
`qbs notes backlog`, `qbs notes specs` and `qbs notes research` print. They are
shared by every worktree and never committed with the code.

## Item format

Each item is one file, `<backlog>/items/<NNN>-<slug>.md`, where `NNN` is the
next unused number padded to three digits. Create it with
`qbs backlog new "<title>"`, which claims the number safely when several
sessions add items at once and prints the new file's path; then fill in the
file:

```markdown
---
title: Clicking coordinates in chat no longer sets the arrow
kind: bug
area: chat
status: open
source: play-test, 21 Oct 2026
created: 2026-10-21
blocked-by: 009, 011
tags: regression, input
---

What was seen or asked for, with links and screenshots.
```

- `status` is one of `open`, `doing`, `done`, or `dropped`.
- `kind` and `area` are free text. Reuse values that other items already use.
  When the item belongs to a domain or feature, set `area` to the directory
  name used in `<specs>` and `<research>`.
- `tags` is optional: comma-separated free-text labels for anything that cuts
  across kinds and areas, such as `architecture`. Reuse existing tags. Leave
  it out when the item has none.
- The `live-test` tag means the item needs a person to try it before it
  ships, such as how something looks or feels. `/backlog-session` leaves it
  out of auto-picks unless the user asked for a live test, and a session
  working it hands the branch to the user to try before pushing.
  `/backlog-dispatch` also tags with it what waits on something only the user
  can supply, such as a secret or a device.
- `blocked-by` is optional: the numbers of items that must be `done` before
  this one starts. Leave it out when nothing blocks the item.
- Store images and captured output in `<backlog>/items/assets/` as
  `<NNN>-<n>.<ext>`. Embed images with a relative path, such as
  `![Arrow stays put](assets/012-1.png)`, and link other files, such as
  `[Test output](assets/012-2.txt)`, so they open in `qbs backlog` and any
  Markdown preview.
- Never renumber or rename item files. Other records refer to items by number,
  for example "Backlog 012".

## Working an item

- Read the item first, and set it to `doing` when work starts.
- Keep the original report. Add what you learn under a dated
  `## Findings (<date>)` heading. Put long notes in
  `<research>/<area>/<slug>.md` and link to them.
- Do not start an item while any item in its `blocked-by` is not `done`.
- A small fix can go straight from the item. For larger work, write
  `<specs>/<area>/spec.md`, then add its slices as items in that area, with
  `blocked-by` giving their order. Link the spec from the original item.
- When an item's area has a spec, read the spec before working the item.
- When the work is finished, set the item to `done` and say what resolved it,
  such as a commit or PR. Set an item to `dropped` only with a stated reason.

## Running a list of items

`/backlog-dispatch` prepares a run and starts it when you say so. Give it a tag, a
kind, an area or a spec, and it works like a goal: it goes on until no item that
matches is left to work. Item numbers or a count give it a fixed list. It asks one
round of questions on what is open, writes the list, prints a goal prompt and stops.
Paste that prompt in a fresh session, or say "go" in the same one, and the run starts.

One top session, the only one you type in, works one or more lists. It opens a
session running `/backlog-session` for each item, a few at a time, and checks
the results. It picks how many run at once from the computer and the account's
limits, and the cheapest model that does each item reliably, unless you say.
Questions, approvals, missing specs and items that fail go to a board meeting
(`/board-meeting`) before they reach you, unless a rule on the list such as "ask
me" keeps them yours. The skill keeps these beside `items/`:

- `<backlog>/dispatch/<name>.md`: one named list, with the session working
  each item, its model, each outcome, what waits on an item under **Next**, your
  answers and any standing rules under **Rules**, and the endings of the run, with
  the proof each one shows, under **Ends**. It is yours to edit; it is reread before
  every round.
  `/backlog-dispatch resume` carries on every list that has started and is
  unfinished, and `resume <name>` starts or carries on just that one, from any
  account. No item sits on two lists that have started and are unfinished. Ask
  the skill for a run that restarts by itself when a usage limit, a crash or a
  restart of the computer may end it.
- `<backlog>/dispatch/briefs/<name>.md`: what every session of that list must
  know, written once and kept after the run.
- `<backlog>/side-by-side.md`: what is safe to run at the same time in this
  project, what must take turns, and, where one is set, the **Limit** on
  sessions running at once across every list. A session that clashes
  with another over something new adds it under **Take turns**.

## Specs and areas

A spec's area is its directory's name in `<specs>`. `<specs>/<area>/spec.md` is the
design; the items with `area: <area>` are its to-do list. Specs get no
separate ticket files. When the project has a road map, `<specs>/roadmap.md`, its
milestones, in order, list their specs and loose items. Older
`<specs>/<area>/tickets/` folders are legacy context: leave finished ones in
place, and convert open ones to items only when asked.
