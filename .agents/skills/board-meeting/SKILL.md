---
name: board-meeting
description: "Hold a board meeting: the roles the user picks, such as CEO, architect or artist, each become an agent, debate a topic with each other, and agree a plan, milestone, road map or decision. Use when the user calls a board meeting, wants several roles to brainstorm a direction together, such as a product plan, a storyline or a gameplay loop, or wants an executive decision, such as which option to take or whether to approve an action."
---

# board-meeting

You are the **chair**. Each **seat** the user fills is an agent of its own. The
seats bring the ideas and argue them out; you seat them, carry what they say to
each other, name what is in dispute, and write up what they agree: a plan, a
milestone, a road map or a decision. The user owns the company: the board
advises, and the user decides unless a decision meeting is called for them.

[ROLES.md](ROLES.md) holds the roster, in groups, and the house rules every seat
follows. Read it first.

## 1. Seat the board

Ask **"Who's attending this board meeting?"** with the harness's question tool:
one question per group in `ROLES.md`, several picks allowed, each seat with its
**Speaks for** line. Without such a tool, print the roster as a numbered list and
wait. Skip the question only when the user, or a caller, already named who
attends.

In the same ask, add what the meeting should produce (a plan, a milestone, a
road map, a decision) when the user's words leave it open. When they gave no topic, ask
"What's on the agenda?" once the seats are filled.

A role the user types that is not on the roster sits as a Domain expert in that
field. A debate needs two seats, so ask again when only one is filled.

Done when two or more seats are filled and the topic and outcome are known. For
a decision, go on in [DECISION.md](DECISION.md).

## 2. Write the brief

Start the meeting's file, `.research/<area>/board-meeting-<slug>.md`, in the
primary checkout (the first path of `git worktree list`; outside a repository,
the current folder). `<area>` is the domain or feature name in lowercase
kebab-case, reused when the project already has one. Pick a new `<slug>` rather
than write over an earlier meeting. The file opens with `## Brief`:

- **Topic**, in the user's own words, and the **outcome**.
- **Fixed points**: everything the user has already decided, such as theme,
  style, platform, audience, budget or deadline.
- **From the project**: facts that bear on the topic, each with its file path,
  from the README, the domain docs, the road map, the area's spec and any art
  direction.
- **Unknown**: what a seat will want to know that nobody has said.

Done when every decision in the user's words is a fixed point. Show the user the
seats, the fixed points and the unknowns in a few lines, and go on without
waiting.

## 3. Opening round

Start one subagent per seat, all at once, with the named agent `task-agent`
where the harness has it. Give each the absolute paths of `ROLES.md` and the
meeting file, its seat (and field, for a Domain expert), and this ask: read the
house rules, your seat and the brief, then give your two or three strongest
ideas, the one thing the outcome must get right, and a question for another seat
by name. Tell it who else attends.

The seats open **blind**: add their statements to the file, word for word under
`## Opening round`, only once all are in.

Done when every seat's statement is in the file.

## 4. Discussion

Run rounds. In each one:

1. Under a new `## Round <n>` heading, list the **disputes**: where two seats
   want different things, and what each wants.
2. Continue every seat's subagent, all at once (`SendMessage` in Claude Code).
   Ask it to read what is new in the file and take its turn as the house rules
   say. Where the harness cannot, start a fresh one with step 3's paths and
   seat, and ask it to read the whole file, its own earlier turns included,
   before it takes its turn.
3. Add every turn to the file, word for word.
4. Post the round to the user as a conversation, one to three sentences a seat,
   then the disputes it settled and those still open.

Whatever the user says during the meeting becomes a fixed point, and every seat
hears it in the next round.

Done when each dispute is settled, or is down to named options with the seats
behind each. Stop there, after a round in which no seat changed its position, or
after the third round, whichever comes first; what is still in dispute then goes
to the user as options.

## 5. Draft and vote

Write the outcome above the brief, in the format below. Every idea in it came
from a seat, and what each seat **Owns in the outcome** has a place in it. Then
continue every seat once more, as in step 4, for its **vote**: approve, or object
and name the one change that would win its vote. Make a change that no other
seat's position speaks against; record any other as dissent. Add the votes to
the file under `## Vote`.

Done when every seat's vote is in the file and each objection is either made or
recorded as dissent.

```markdown
# <Topic>: <plan, milestone or road map>

Board meeting, <date>. Attending: <seats>. Draft, waiting on the user.

<What the board proposes and why, in three sentences or fewer.>

## <The work itself, one section per part>
<Only when the topic asks for something made: the storyline beat by beat, the
gameplay loop step by step, the look and sound. Write the thing out in full.>

## Decisions
| Decision | Why | Argued by |

## Milestones
### 1. <Name>: <what someone can see, play or use when it is done>
- In: <what it holds>
- Out: <what waits>
- Done when: <a check anyone can make>

## Risks
<Each with the quickest way to find out.>

## Decisions for the user
<Each open dispute: the options, and the seats behind each.>

## Dissent and parked ideas
<Who objected and to what; good ideas left for later, with who raised them.>
```

A milestone outcome has one milestone; a plan or road map has them in order.

## 6. The user decides

Show the user the outcome, then ask each of its **Decisions for the user**, with
the option most seats backed first. Write the answers into the file, move them
to **Decisions** as argued by the user, and change "Draft, waiting on the user"
to "Decided by the user, <date>". A decision the user skips stays where it is,
still open.

A road map or milestone then goes into the project's road map,
`.specs/roadmap.md` in the primary checkout, once the user accepts it. Ask, and
when that file exists, show which of its milestones would be added, changed or
dropped:

- **Yes:** write it there in the format the shared instructions give. Keep every
  reached milestone, number the others in order after them, and link the meeting's
  file once, under the title.
- **No:** leave the road map as it is, and ask whether to delete the meeting's file.

Done when each of the user's answers is in the file and an accepted road map or
milestone is in `.specs/roadmap.md`.

End with the path of each file and one offer for what comes next: `to-spec` to
write up a plan or the next milestone as a spec, or `to-tickets` to break it into
tickets. Start neither until the user picks.
