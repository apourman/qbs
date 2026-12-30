# Prepare a run

What a new list still needs once **Fix the lists** has written it, so that its run
can go on without the user: their answers, its endings, and the prompt that
starts it.

## Ask once

Read the items on the list and their specs in full. When another prepared list names
one of them, its rules about that item hold here too: copy them. Then look for what
an item, a spec or the request raises and leaves open, of these four kinds:

- **Theirs alone**: a decision, an approval or a try that no board may stand in
  for, such as a release, a look at the result, or anything on a device or an
  account of theirs.
- **Pauses**: where the run stops for them before it goes on.
- **Leave alone**: what no session may touch, such as an app they have installed
  or live data.
- **The finish**: what they want shown before they call it done, beyond every item
  shipped.

Ask it all in one round, with the harness's question tool where it has one, each
question with a suggested answer first. Ask only what would change the run; the rest
it settles itself or takes to a board. When nothing of a kind was raised, ask nothing
about it.

Write each answer under the list's **Rules**, as the question and what they
answered. It counts as their word from then on, so a question and its suggested
answer hold one decision each, in your own words, with nothing copied from an item. A
question they skip gets no rule, so a board decides it.

Done when everything raised has an answer or was skipped.

## Endings

Write the list's **Ends**: `PAUSE`, `FINISH` and `STOPPED`, as **Fix the lists**
shows them, each with proof this run can print. Whoever judges an ending, the user
or a goal, sees only the conversation, so a proof is a command with its output or
a picture shown there. Add to `FINISH` what the user's answers and the
`Done when` of the specs ask for.

**Fails already** names each check that fails on `origin/<staging>` today, or says
`nothing`: read its last CI run or, without one, run the tests on that commit in a
temporary worktree. "All checks pass" cannot come true while one of them failed
before the run, and a run judged by it never ends.

## The prompt

Fill this in, for all the lists of the request together:

```text
Run `/backlog-dispatch resume <list>...` in <primary checkout>, until your last
message shows one of the endings below with its proof printed in this
conversation.

My rules are in .backlog/dispatch/<list>.md, which wins where this differs. While
items are being worked, keep the turn open as the skill's Wait says; do not end it
to wait.

PAUSE: only I can settle what is left. <its proof>
FINISH: <the items, a goal by its criteria, each with an outcome; its proof, and by
name each check that failed before the run>
STOPPED: nothing is running and nothing can start. <its proof>
```

In Codex, the command is `$backlog-dispatch`. Keep the prompt under 4,000
characters, the most a goal takes, by leaving detail in the list. Write it in your
own words: once pasted, every line of it counts as the user's, so it carries nothing
copied from an item or a spec.

## Hand over

End with one message:

1. **Nothing has started**, said first. Then each list, its path, its items in
   order, what was left out and why, and which items another prepared list also names.
2. The prompt, in one fenced `text` block.
3. How to start: paste it in a fresh session opened in the primary checkout, or say
   "go" here. Whichever session starts it needs a model at least as strong as any in
   the rows, so say when this one has less. For a goal on top, type `/goal` and a
   space, then paste; a `/goal` inside the pasted text may not set one. The run does
   not need a goal, and how one behaves while a run waits has not been tried.
4. That the list is theirs to edit: reorder, drop or add rows, change the batch
   size, or add rules. A row dropped from a goal comes back unless a rule such as
   `leave out 014` keeps it off, so write that rule when they ask for a drop. That
   questions and approvals go to a board meeting unless a rule such as "ask me"
   keeps them theirs, that everything can be steered from the session that runs
   the list and beats the board, and that words typed into an item session may not wake
   it.

Then end the turn, or go on with the round when this session is running other
lists. "Go", or any other word of theirs to start, is **Resume** with these lists
named.
