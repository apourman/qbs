---
name: update-readmes
description: Update READMEs to the README standard, from the directories the current work changed up to the repository root. Use when the user says "update the readmes" or asks for a README cleanup, or a README has grown bloated with history or agent notes.
---

# update-readmes

A README is the **front door** of one module: it tells a reader who just
cloned the repository what the module is, how to use it, and where to go
next.

## The standard

**One README per module.** A module is a directory a reader would open on its
own: a package, a project with its own build file, an app, a tool. Plain
source folders inside a module get no README.

**Parents link down.** A README whose directory holds modules lists them in
a table, one row each: the module's name, linked to its README when it has
one, and one line on what it is for. Everything else about a child module
lives in the child's README, so each fact has one home.

**Sections follow the reader's path.** Open with one paragraph: what the
module is, who it is for, and what it needs to run. Then only the sections
the module has a reader for, in this order: Install or Use, Options, Modules
(the module table), Build, Tests, Releases. Each section is the few lines a
reader acts on: a command, a setting, a table. A section that outgrows a
screen moves to a child README or `docs/`, linked from one line.

**Draw the topology when there is one.** When a module has child modules, or
connects to other packages, services or stores, one Mermaid `flowchart` right
after the opening paragraph shows what connects to what. Nodes are the child
modules, named as in the Modules table, and the outside systems; edges say
what passes between them. A child's diagram zooms in on its own box and does
not redraw its parent's. Skip the diagram when there is nothing to connect, or
a single connection a sentence can say, and never draw the `domain` /
`application` / `adapters` layers every package shares.

So it renders the same on GitHub and Forgejo, write it as a fenced `mermaid`
block holding a `flowchart`: each forge ships its own Mermaid version, so
newer and beta diagram types can render on one and fail on the other. Leave
out `click`, `style`, `classDef` and `%%{init}%%`, so each forge applies its
own light and dark theme. Keep the block under 5,000 characters, Forgejo's
default `MERMAID_MAX_SOURCE_CHARACTERS`; past it, Forgejo shows an error
instead of the diagram.

**Present tense, current state.** An unfinished module says so in one
sentence of status: what works now and what is still missing.

**What moves out**, and where it goes:

| Material | Home |
| --- | --- |
| How the module got here: spikes, tried and dropped designs, "began as" | git history; the changelog for released changes |
| Backlog, ticket and issue numbers | the backlog item or issue itself |
| A file-by-file tour of the source | doc comments in the code |
| Notes for agents or developers working locally: hooks, test seams, gotchas, environment variables for one-off checks | an `AGENTS.md` beside the README, linked from one line at the README's end |

A README links only to files a fresh clone has. The project's notes (backlog,
research, specs and artifacts) stay out of Git, so they are not among them.

**Tables link their files.** Every file or directory a table's file or
directory column names links to it, as [`host.rs`](host.rs) does, when it
exists in a fresh clone. Names of files created at run time, such as a log
beside an installed DLL, stay unlinked.

## 1. Scope

List the directories the work changed:
`git diff --name-only <base>...HEAD` plus the uncommitted changes, where
`<base>` is the branch the work will merge into. When the user names a
directory instead, the scope is every module under it.

Name every README the change deleted (`git diff --name-only --diff-filter=D
<base>...HEAD`, plus uncommitted deletions) too, since its directory may no
longer exist. Its nearest surviving ancestor README is in scope, and so are the
ancestors above it.

For each changed directory, take the README of its nearest module, then each
ancestor README up to the repository root. A changed directory inside a new
module with no README gets one when it meets the module test above. Ancestors
get the same whole-README audit (step 2); their facts are updated only for the
rows and links that point at their children.

## 2. Rewrite, deepest first

Work through the scoped READMEs from the deepest directory up, so each parent
links to a child that is already finished. For each one, in this order:

1. **Audit the whole README against the standard**, not only the lines the
   diff touched. Read it top to bottom and mark everything the "What moves
   out" table sends elsewhere, plus any section that outgrew a screen. A
   file-by-file tour that is still accurate is still misplaced.
2. **Move the marked material out** before touching any fact: to its home in
   the table: add to the `AGENTS.md` beside the README, creating it when none
   exists, and keep only what is still true there. Move a file-by-file tour
   into doc comments in the code, or drop it where they already say it. Do
   not update a row or line whose home is elsewhere; move it.
3. **Bring the facts that are left up to date**, checking each against the
   code, build files and `--help` output rather than the old text.
4. Add, fix or remove the module rows for its children.

When a change deleted a child README (modules merged or removed), the parent
gets the same full pass, and the child's content is not pasted in. Read the
deleted README from the base (`git show <base>:<path>`) and sort each part
through the "What moves out" table: keep what the parent's reader needs, send
the rest to its home (doc comments, `AGENTS.md`, the changelog or `docs/`), and
drop what is stale. A parent that grows by most of the child's length has
skipped this.

Applying the standard is not a style rewrite, and it is in scope even when
the work touched one line of the README.

## 3. Check diagrams

Every diagram's child-module nodes match rows in its README's Modules table, and
every diagram block stays under the character limit above.

## 4. Run the check

Copy [`check-readmes.sh`](./check-readmes.sh) to `tools/check-readmes.sh`,
replacing an older copy, and run `sh tools/check-readmes.sh`. It fails a
section over 350 words, a README over 1,200, a section naming more than five
source files, a link into the project's notes or anywhere else outside the
repository, a cited backlog or ticket number, an unlinked file in a table
cell, and a broken relative link or `#anchor`. Fix what it names; move the
material out rather than trimming words to fit. Add the command to the
repository's test command so the gate keeps READMEs within the standard.

## 5. Report

Done when `sh tools/check-readmes.sh` passes and every scoped README meets
the standard.
List each README and `AGENTS.md` created or changed, with a line on what moved
out and where. Leave the changes uncommitted unless the user asked for a
commit.
