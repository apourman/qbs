# Decision meetings

The board rules on one or more questions, approvals included, such as "may this
branch be force-pushed?" or "which of these two?". `SKILL.md` steps 1 and 3
hold; the rest is here, in place of steps 2 and 4 to 6.

## Who decides

The user, as in any meeting. The board's vote is the decision only when a
caller, such as `backlog-dispatch`, gives the seats and questions and says the
board decides for the user. That meeting asks the user nothing.

## 1. Brief

Start the meeting's file as `SKILL.md` step 2 does, at the caller's path when it
gave one. A question is an **approval** when one of its options does something
that needs the user's leave, shipping past a final-review finding included. For
each question, its `## Brief` holds the options, with "refuse" among those of an
approval, and the facts behind each. Check the facts yourself in the repository
or on the forge, naming the file or command, and mark what you cannot check as
the asker's claim. The user's words that bear on a question are fixed points.

Done when every option of every question has its facts.

## 2. Blind opening, one round, vote

Open as `SKILL.md` step 3 does, but ask every seat to pick one option for each
question and say why. A question on which all pick the same is decided.

On the rest, hold one round as in `SKILL.md` step 4, then continue each seat
once for its vote. More than half the seats carry an option. An approval is
refused when it gets less, or when it rests on a claim you could not check; any
other question without a majority goes to the leading option that is easiest to
undo.

Done when every question has a decision. End there: a meeting where all agree at
the opening has no round and no second vote.

## 3. The file

Write the outcome above the brief, with each seat's picks and any later turns
kept below it:

```markdown
# <Topic>: decision

Board meeting, <date>. Attending: <seats>. Decided by the board for the user, <date>.

## <Question>
- Decision: <the option>
- Reason: <why>
- Backed by: <seats>
- Objected: <each seat and why, or nobody>
- Allows: <the exact action, on which branch at which commit, under which conditions>
- Does not allow: <the nearest things it leaves out>
- Would change it: <the fact that would reopen it>
```

**Called for the user:** write that header last, once every question is filled
in, since the caller takes it as the sign the meeting is over. End with the
file's path and, per question, the decision and what it allows. When the harness
refuses the write, put the whole file in that last message.

**Called by the user:** the header says `Draft, waiting on the user` instead.
Ask them to take or change each decision, write their answers in, and mark it
`Decided by the user, <date>`.
