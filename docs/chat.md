# The chat

Each project has a chat. You say what you want built or changed, and it does the rest: it plans, gives
the parts to [workers](workers.md), checks what they made and brings it into the project. It is the first
tab of the project's page, and its lane in the [workshop](workshop.md) has a box to write to it, its
question and what waits for your check.

It needs what workers need: sandboxes, which **Setup** makes ready, and `qbs workers sign-in` once in a
terminal. The chat says so when one is missing, and keeps what you wrote.

## Talking to it

- **Several things at once** are fine. Parts that touch different files are built at the same time, up
  to three unless you [choose another number](workers.md#what-it-takes).
- **Change your mind** while they work. The chat passes it on to the worker.
- **Close the page** whenever you like. The work goes on, and the conversation is there when you come
  back, also after qbs was closed. Closing qbs, or a crash, interrupts the chat and the
  workers, and **Carry on** has them [go on](workers.md#stopping-and-carrying-on) once qbs is there again.
- **Stop** beside **Send** ends what the chat is at. Its workers go on. Write to it to have it go on.
- **A question** has answers to press. You can also write another one.
- **The model** of each worker is the chat's choice: the cheapest that will do. Name one, and it takes
  that.

## Model, tokens and plan

Under the box for your message are the model that the chat runs on, how hard it thinks and how full
the conversation is. You can change the first two there. The change holds from the next answer on,
and until then the page says what is still in use.

Beside the chat are what is left of your plan and the tokens that the project's chat and workers
used today, for each model. Each worker shows its model, how long it has worked and its tokens.

Every number is what Claude's own command says, asked without using tokens. What it does not say
is left out. Where it gives no plan limits, such as with a key in place of a plan, or says them in
a way that qbs does not know, the page says so. No amount of money is shown. Claude marks the
question about the limits as experimental, so a newer version may stop answering it.

## What it does with the project

Finished work goes to the staging branch on your computer, as one step for each worker. The chat
checks each piece first, in a sandbox. It publishes and releases nothing. In a project saved in the
Forgejo that qbs works with, [its own](forgejo.md) or yours, qbs sends the branch there by itself.

## What is left for you

A sandbox cannot try everything. When a worker lists something, the chat shows the list with **Waiting
for your check**, and the work is not done until you press **I checked it**. That runs code a worker
wrote on your own computer, so look at what changed first.

## What it can see

Only its own project, the web through a search, and nothing else of your computer. It can add to the
backlog but not delete from it or mark anything as done.

A project that cannot be built in a sandbox has a chat too. It talks and keeps the backlog, starts no
workers and says why.
