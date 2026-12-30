---
name: to-spec
description: "Turn the current conversation into a spec and publish it to the project issue tracker: no interview, just synthesis of what you've already discussed."
---

This skill takes the current conversation context and codebase understanding and produces a spec. Do NOT interview the user; just synthesize what you already know.

This skill produces exactly one specification artifact. Every specification
owns one feature directory and is stored as that directory's `spec.md`.
Ticket creation is a separate workflow owned by `to-tickets`; run that skill
only when the user explicitly requests tickets. A successful `to-spec` run
leaves implementation ticket creation to a later, explicit `to-tickets` run.

Use the repository's local Markdown tracker convention and canonical triage
statuses when no repository-specific tracker configuration is present.

`<specs>` below stands for the folder that `qbs notes specs` prints.

## Process

1. Explore the repo to understand the current state of the codebase, if you haven't already. Use the project's domain glossary vocabulary throughout the spec, and respect any ADRs in the area you're touching.

2. Sketch out the seams at which you're going to test the feature. Existing seams should be preferred to new ones. Use the highest seam possible. If new seams are needed, propose them at the highest point you can. The fewer seams across the codebase, the better - the ideal number is one.

Check with the user that these seams match their expectations.

3. Resolve the specification directory before writing. Search `<specs>/` for
   an existing `spec.md` whose subject matches the current request. If one
   matches, update that spec in place. If an existing directory contains one
   legacy top-level specification file but no `spec.md`, migrate that file to
   `spec.md` before updating it. If no matching specification exists, create a
   new stable, lowercase kebab-case feature directory.

   Write exactly one spec at `<specs>/<domain-or-feature>/spec.md`, then publish
   that spec record to the project issue tracker. Never create a second
   top-level specification file in an existing spec directory. Other files
   such as `validation/`, research notes, handoffs, and explicitly
   named backlog artifacts may remain alongside `spec.md`, but they are not
   additional specifications. Apply the `ready-for-agent` triage label - no
   need for additional triage. The completion output is the spec itself; do
   not create, derive, or publish implementation tickets during this workflow.
   If tickets are wanted, stop after the spec and ask the user to run
   `to-tickets` separately. When `<specs>/roadmap.md` has the milestone this
   spec serves, add the spec's directory name to its `Specs:` line.

4. Compare every original requirement with the finished spec, fix what is
   missing, and report each one as `complete`, `partial`, `missing`,
   `ambiguous`, or `unrequested`, with the spec section that shows it. List
   the assumptions and open risks that remain.

## Spec paths

`<specs>` is the canonical home for specifications. Every spec has one
domain-or-feature directory and exactly one canonical file: `spec.md`. Do not
put new specs directly in `<specs>`, and do not use a slugged filename for the
canonical spec. The directory name is part of the spec's identity and groups
related research, specifications, and implementation tickets.

<spec-template>

## Problem Statement

The problem that the user is facing, from the user's perspective.

## Solution

The solution to the problem, from the user's perspective.

## User Stories

A LONG, numbered list of user stories. Each user story should be in the format of:

1. As an <actor>, I want a <feature>, so that <benefit>

<user-story-example>
1. As a mobile bank customer, I want to see balance on my accounts, so that I can make better informed decisions about my spending
</user-story-example>

This list of user stories should be extremely extensive and cover all aspects of the feature.

## Implementation Decisions

A list of implementation decisions that were made. This can include:

- The modules that will be built/modified
- The interfaces of those modules that will be modified
- Technical clarifications from the developer
- Architectural decisions
- Schema changes
- API contracts
- Specific interactions

Do NOT include specific file paths or code snippets. They may end up being outdated very quickly.

Exception: if a prototype produced a snippet that encodes a decision more precisely than prose can (state machine, reducer, schema, type shape), inline it within the relevant decision and note briefly that it came from a prototype. Trim to the decision-rich parts, not a working demo, just the important bits.

## Testing Decisions

A list of testing decisions that were made. Include:

- A description of what makes a good test (only test external behavior, not implementation details)
- Which modules will be tested
- Prior art for the tests (i.e. similar types of tests in the codebase)

## Out of Scope

A description of the things that are out of scope for this spec.

## Further Notes

Any further notes about the feature.

</spec-template>
