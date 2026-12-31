# The chat

Each project has a chat. You say what you want built or changed, and it does the rest: it plans, gives
the parts to [workers](workers.md), checks what they made and brings it into the project. It is the first
tab of the project's page, and its lane in the [workshop](workshop.md) has a box to write to it, its
question and what waits for your check.

It needs what workers need: sandboxes, which **Setup** makes ready, and
[the sign-in to Claude](workers.md#before-the-first-one), once. The chat says so when one is missing, and keeps what
you wrote.

## Talking to it

- **Several things at once** are fine. Parts that touch different files are built at the same time, up
  to three unless you [choose another number](workers.md#what-it-takes).
- **Change your mind** while they work. The chat passes it on to the worker.
- **Close the page** whenever you like. The work goes on, and the conversation is there when you come
  back, also after qbs was closed. Closing qbs, or a crash, interrupts the chat and the
  workers, and **Carry on** has them [go on](workers.md#stopping-and-carrying-on) once qbs is there again.
- **Stop** beside **Send** ends what the chat is at. Its workers go on. Write to it to have it go on.
- **A question** has answers to press. You can also write another one.
- **The model** of each worker is the chat's choice: the cheapest that will do, or one of [Codex's](workers.md#codex-as-a-worker) once
  you signed in to that, or a [free one](workers.md#free-models) once you allowed those. Name one, and it takes that.

## A worker's question

A worker that cannot go on without a decision asks and waits. The chat answers by itself only what you told it or
what your project's notes say, and says that it did: the chat shows what the worker asked and what was answered.
Everything else it asks you, with answers to press. It makes up no approval. To delete or publish something, to spend
money and to approve anything stays yours to say.

The lane shows the worker and its question while it waits. Meanwhile others work, and on a list, items that change the
same files wait with it.

## Working through the backlog

Tell it what to take: one item, some of them, the next five, or all that match a word, such as "do everything
about the harbour". It reads them, puts them in order on a list beside the chat, and works through that:

- An item that waits for another (`blocked-by`) starts once that one is done.
- Items that would change the same files are not built at the same time.
- No more of them start than [work at once](workers.md#what-it-takes), so the rest of the list stays yours to change.
- An item that waits for your check holds up only what waits for it. Press **I checked it**, and the chat goes on
  with those by itself.
- One that fails twice, or needs something only you have, is left, with the reason.

At the end of each item stands what was done, what is left for you to check, and what only you can judge, such as how
something looks. A worker names a picture there when its sandbox could draw one.

**The list is yours.** **Move up** changes the order. **Take out** ends an item, and stops a worker that is at it; what
it made is kept, and the item says so. Only you can put it back. **Stop the list** has nothing more of it start, and what
is at work is still checked and brought in. **Stop** beside **Send** and **Stop all** stop the list too. **Go on** has it
go on, also when nobody is at it any more, such as after you stopped one of its workers.

An item that you mark as done yourself counts as done, also when a worker's work on it is not in the project yet. The
list says so.

## Seeing it run

Ask the chat to show you the project. It runs it in a sandbox of its own and gives you an address
like `http://harbor-1a2b3c4d.localhost:43121/`, which only this computer reaches. The project's page
and its lane show it with **Stop**, and the address stays the same the next time.

- Plain web files are served from the top of the project. A server of its own is started with the
  command that the chat works out, which also installs what it needs. A database in Docker works:
  Docker runs inside the sandbox, and keeps what it has on a disk of its own.
- It is the project as it is in your history, not the files in your folder. Work that is brought in
  shows there after a moment, since the server starts again.
- What runs there is code that a worker may have written. The sandbox gets no folder of your
  computer, and the page at the address is a site of its own to your browser, apart from qbs's.
- When it does not start, the page says why. **Stop all** and closing qbs end it, and clearing the
  project's sandboxes also deletes what Docker kept.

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

A project that cannot be built in a sandbox has a chat too. It talks and keeps the backlog, takes no items of
it, starts no workers and says why.
