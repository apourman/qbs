# Taking the place of an older qbs, contract 1

After an update from its page, the qbs that serves the page has the newly installed one take over in
the same process, at the same address. The older version starts the newer one here, so every later
qbs keeps to this.

## The start

The older qbs replaces its own process with the installed program (`exec`), with the arguments and
the environment that it was started with itself, and one variable more:

```text
QBS_RESTARTED=5,6
```

| What | Meaning |
| --- | --- |
| The variable is there | This qbs takes the place of another. Whoever started that one has its address and its window. |
| Its value | The numbers of the open file descriptors that listen at the older one's port, with commas between them: the one at `127.0.0.1`, and the one at `::1` where the computer has it. |

It does so only for `qbs app` and `qbs backlog`, once every request is answered. The ports stay open
all along, so no other program can take them, and a browser that connects meanwhile waits.

## What the newer qbs does

- It serves the page at those ports. It does not ask what is there, since that would be itself.
- It opens no window and no browser, and prints nothing on standard output.
- It takes the ports and the variable first of all, so that no program it starts gets either.
- It lets browsers in anew: the pass from the older one no longer counts.
- When none of the ports can be used, it starts as `qbs app` otherwise does, just as quietly.

The page of the older qbs has a ticket for the newer one, signed with the user's key as every
ticket is, and dated 30 seconds ahead. That is how long the page waits. After that it tells the user
to click the icon, which starts the newer qbs as usual.

## Later versions

The variable, and what it means that it is there, stay. An older qbs starts only a version that is
newer than itself.
