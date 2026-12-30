---
name: backlog-add
description: Add one or more items to a project's backlog as structured Markdown, with any screenshots or images saved beside them and embedded so they show in the rendered file. Use when the user reports a bug, idea, or play-test note to log, or asks to add something to the backlog.
---

# backlog-add

Turn what the user said (and any images they gave) into backlog items in
`<backlog>/items/`, following the format in `docs/agents/backlog.md`, which
owns the naming, field, and image rules. Capture, then stop at the report.

`<backlog>` and `<specs>` stand for the folders that `qbs notes backlog` and
`qbs notes specs` print.

## 1. Split

Read the user's words after the skill name and the conversation. Each distinct
bug, ask, or idea becomes its own item. When it is unclear whether two notes
are one item, keep them as one.

## 2. Match

Read the existing items' frontmatter and pick `kind`, `area`, and any `tags`
as the format doc describes. Tag an item `live-test` when the reporter says
it needs a person to try it before it ships, such as how something looks or
feels. When an open or `doing` item already covers a note, add to that item
under a dated `## Findings (<date>)` heading instead of creating a
duplicate, and say so.

## 3. Write

Create each new item with `qbs backlog new "<title>"`, which claims the next
number and prints the file's path, then fill that file in. Fill every
frontmatter field: a plain-language `title`, `status: open`, and a `source`
naming who or what reported it and when (`user idea, <date>` for something the
user just thought of). Add `tags` only when they fit, and `blocked-by` only
when the user names items that must finish first. When `<specs>/<area>/spec.md` exists, name it
under Notes as `specs/<area>/spec.md`. Structure the body under these headings,
leaving out any with nothing to say:

```markdown
## What happened
What was seen or asked for, in the reporter's terms.

## Expected
What should happen instead.

## Steps to reproduce
1. Numbered steps, when known.

## Screenshots
![What the image shows](assets/012-1.png)

## Notes
Links, environment, guesses about cause, related items ("Backlog 007").
```

Keep the reporter's own words where they matter; your summary goes in the
title.

## 4. Images

Copy every image the user gave into the item's assets as the format doc
names them, and embed each with alt text describing what it shows. A pasted
image often comes with a file path the harness attached; use that. When no
path is reachable, ask the user for one, and write the item meanwhile with a
`TODO: screenshot` line in its place.

## 5. Report

Done when every note is in an item and every embedded image path exists on
disk. List each item as `Backlog NNN: <title>` with its file path, plus any
item you appended to instead.
