# Taking the place of an older qbs, contract 1

After an update from its page, the qbs that serves the page has the newly installed one take over
at the same address. The older version starts the newer one here, so every later
qbs keeps to this.

## The start

On Linux and macOS, the older qbs replaces its own process with the installed program (`exec`). On
Windows, where no program can, it starts the installed one as a child, stops listening and doing
anything else, and only waits for it: whoever started the older one sees one process that goes on,
and gets the status that the newer one ends with. A later update makes that one wait in turn.
When Windows takes the newer one for a virus, then or while it runs, the older one puts its own file
back in the place of the installed program.

The newer qbs gets the arguments, the folder, the standard input and outputs and the environment
that the older one was started with itself, and one variable more:

```text
QBS_RESTARTED=5,6
```

| What | Meaning |
| --- | --- |
| The variable is there | This qbs takes the place of another. Whoever started that one has its address and its window. |
| Its value | The numbers of the open file descriptors, or on Windows of the inherited socket handles, that listen at the older one's port, with commas between them: the one at `127.0.0.1`, and the one at `::1` where the computer has it. |

Before the start, the older one lets go of the Forgejo that comes with qbs, which goes on running
and is the newer one's to end. It also ends its workers and chats and saves what they made, before
it gives its page the ticket for the newer one, since that can take minutes.

It does so only for `qbs app` and `qbs backlog`, once every request is answered. The ports stay open
all along, so no other program can take them, and a browser that connects meanwhile waits.

An older qbs that closes, for this or for `/api/stop`, holds a lock on the file `closing` beside
its own lock for each folder of projects (`~/.local/share/qbs/lanes-held/<hash of the folder>/`)
until what its workers made is saved. A newer one waits for that lock before it looks after what
an earlier qbs left.

While somebody works in it, what it answers at `/api/app` says who in `atWork`, so that `qbs update`
of another version can ask first.

## What the newer qbs does

- It serves the page at those ports. It does not ask what is there, since that would be itself.
- It opens no window and no browser, and prints nothing on standard output.
- It takes the ports and the variable first of all, so that no program it starts gets either.
- It lets browsers in anew: the pass from the older one no longer counts.
- On Windows it first takes each port from the completion port of the older qbs
  (`FileReplaceCompletionInformation`), which the handle still belongs to. Without that it cannot
  wait for a connection there.
- When none of the ports can be used, it starts as `qbs app` otherwise does, just as quietly.

The page of the older qbs has a ticket for the newer one, signed with the user's key as every
ticket is, and dated 30 seconds ahead. That is how long the page waits. After that it tells the user
to click the icon, which starts the newer qbs as usual.

## Later versions

The variable, and what it means that it is there, stay. An older qbs starts only a version that is
newer than itself.
