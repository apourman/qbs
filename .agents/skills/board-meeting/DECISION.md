# Decision meetings

The board rules on one or more questions, approvals included, such as "may this
branch be force-pushed?" or "which of these two?". `SKILL.md` steps 1 and 3
hold; the rest is here, in place of steps 2 and 4 to 6.

## Who decides

The board's vote is the decision only when `backlog-dispatch` calls the meeting,
giving the seats and questions and saying the board decides for the user. That
meeting asks the user nothing. In any other, the user decides.

## 1. Brief

Start the meeting's file as `SKILL.md` step 2 does, at the caller's path when it
gave one. A question is an **approval** when one of its options does something
that needs the user's leave, shipping past a final-review finding included. For
each question, its `## Brief` holds the options, with "refuse" among those of an
approval, and the facts behind each. Where the asker gives no option that would
get the work done, say so: each seat then brings its own in its opening. Check
the facts yourself in the repository or on the forge, naming the file or
command, and mark what you cannot check as the asker's claim. The user's words
that bear on a question are fixed points.

Done when every option of every question has its facts.

## 2. Blind opening, one round, vote

Open as `SKILL.md` step 3 does, but ask every seat to pick one option for each
question and say why. A question on which all pick the same is decided.

On the rest, hold one round as in `SKILL.md` step 4; a question the seats then
agree on is decided, and on what is left continue each seat once for its vote.
More than half the seats carry an option. An approval that gets less is refused;
any other question without a majority goes to the leading option that is easiest
to undo. However the seats agree or vote, an approval that rests on a claim you
could not check is refused.

Done when every question has a decision; the meeting ends as soon as nobody
disagrees.

## 3. Write a missing spec or tickets

Only when `backlog-dispatch` says the meeting writes them. Once the design
questions are decided, run `to-spec` when there is no spec yet, then
`to-tickets`, in the primary checkout, only for what is not built yet. Spec and
tickets stay local files, the tickets as backlog items: publish neither to a
hosted tracker, whatever the project's is. Before the spec is written, sort what
others wrote as `to-tickets` step 1 says; a proposal from anyone but a maintainer
goes in neither, and is named in the meeting's file. The board stands in for the
user in both: continue every seat once with the test seams and the draft
breakdown, and make each change that more than half of them want. Add the
tickets' numbers to the `blocked-by` of the item they came from, if any.

Done when the spec is in `.specs/<area>/spec.md` and everything it asks for is built
or in an open item with that `area`.

## 4. The file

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
- Wrote: <the spec and the tickets' numbers, when it wrote any>
- Would change it: <the fact that would reopen it>
```

**Called by `backlog-dispatch`:** write that header last, once every question is
filled in, since the caller takes it as the sign the meeting is over. End with
the file's path and, per question, the decision and what it allows. When the
harness refuses the write, put the whole file in that last message.

**Otherwise:** the header says `Draft, waiting on the user` instead. Ask them to
take or change each decision, write their answers in, and mark it `Decided by
the user, <date>`.

Done when the file, or the last message where the write was refused, holds every
question's decision under a header that says who decided.
