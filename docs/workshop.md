# The workshop

The first page of qbs. Every project has a lane there, side by side or **One under another**, as
you left it in this browser.

## A lane

- **A question** of the project's [chat](chat.md) has its answers to press. It is the same question
  that the chat shows: an answer in one of them counts for both, and only the first one counts.
- **Waiting for an answer** has the workers that [asked something](workers.md#when-a-worker-asks) and wait,
  each with its question.
- **Waiting for your check** lists work that no [worker](workers.md) could check to the end. Open one
  for the list, what changed and **I checked it**.
- **Workers** are those at work, and up to three that ended in the last three days. Open one for all
  it did. The others are on the project's page. A project that cannot be built in a sandbox says so here.
- **Interrupted work,** after qbs was closed or when the limit of your plan is reached, stands above
  the rest with until when that is. **Carry on** has all of it [go on](workers.md#stopping-and-carrying-on).
- **Working through the backlog** is there while the chat [does that](chat.md#working-through-the-backlog): how many items
  are done, which is next, and **Stop the list**. The whole list is in the chat.
- **Next in the backlog** has the first items that wait for nothing, and how many are to do.
- **● Running** has the [address](chat.md#seeing-it-run) at which the project is open now, and **Stop**.
- **Where its code is saved** stands at the bottom, above the box in which you write to the chat. A text you did
  not send is kept, and is in the chat's own box too.

A filled triangle ▲ stands for a question, a chat that cannot go on, or interrupted work, and an empty box for a check. The line at the top
counts them. Press a count to go to the next one. The list of projects at the left has the same marks on every page.
Beside the counts you choose how many workers work at once, in all projects together, and **Stop all** ends everything that runs.

Below the lanes is everything else that waits for you, what is in progress, your own
[notes](notes.md), what is next in all projects, the latest notes and the projects you removed.

## A project's page

The name of a lane opens it, with four tabs:

| Tab | What it has |
| --- | --- |
| **Chat** | The conversation, the list it works through, the workers, where the code is saved, and the [model, tokens and plan](chat.md#model-tokens-and-plan) |
| **Backlog** | What is to do, in progress and done, where everything is, what Claude remembers, and **Remove from qbs**. **Board** opens the whole board. |
| **Notes** | Specs, research and pages |
| **Releases** | Each version that has a tag in the project's Git repository on this computer, and the patch notes in its `artifacts/releases/` |
