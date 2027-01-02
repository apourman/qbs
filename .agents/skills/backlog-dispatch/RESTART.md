# Restart a run from outside

A run lives in one conversation, and nothing inside it can start it again once
that ends for good. Something outside can: it starts a fresh session on
`/backlog-dispatch resume`, and the list files carry the rest. Set it up only
when the user wants a run that restarts by itself.

| What ended the run | What brings it back |
| --- | --- |
| A usage limit, in the desktop app or an open terminal | Claude Code itself, where **Auto-continue when limits reset** is on |
| Another usage limit, a crash, a turn that ended early | **The loop**, or **The app's scheduler** |
| A restart of the computer | The same two, the loop only with **At boot** |

## The loop

`scripts/restart.py` looks at the unfinished lists every few minutes. It starts the
user's own agent command, with `/backlog-dispatch resume <list>...` added as its
last argument, on the lists nobody works on. It works on Linux and in WSL, with an
agent that can start sessions from a terminal, as Claude Code can.

It runs until every list is finished, or until each one left had a few starts in
a row without a new outcome or is one that Git tracks, which it never starts, and
says which. A list that was only prepared starts when the command names it.
`--help` has the numbers. Beside a run in the desktop app it only watches, and takes
over once that run has stopped.

Give the user this to run in a terminal that stays open, from the project's
primary checkout, with this skill's real path filled in:

```bash
python3 -B <this skill's directory>/scripts/restart.py -- claude -p
```

Theirs to choose is what stands after `--`, since that decides what the agents may
do with nobody there. Name the choices and leave the pick to them:

- `claude -p` starts in the mode their settings name, and refuses whatever that mode
  would ask about.
- `claude -p --permission-mode auto` lets a classifier judge each action in place of
  the user. It suits their own computer.
- `claude -p --dangerously-skip-permissions` checks nothing. It is safe only in a
  container or virtual machine that holds nothing they would mind losing or
  leaking, sign-ins and tokens included.

When the notes are outside the primary checkout, start whichever they pick with
`claude --add-dir "<folder>" "<folder>" -p`, so the agent may write them. Name the
folders that `qbs notes backlog`, `qbs notes specs`, `qbs notes research` and
`qbs notes artifacts` print, those that exist, each in quotes, and never one that
holds the checkout or the home folder. They go before `-p`, since that option takes
every word after it. The loop asks qbs where the lists are once, as it starts: when a
project's notes are to be moved, stop it first.

Item sessions start in the mode of the user's settings, whatever the loop's command
says. For another one, they set `permissions.defaultMode` in
`~/.claude/settings.json`.

The command must run until the agent's turn ends, as `claude -p` does and
`claude --bg` does not. Its output shows once it has ended. Ctrl+C stops the loop
and the agent it started; item sessions go on. A user who wants the run itself to
stop stops the loop first.

**At boot.** Only when the user asks for a run that survives a restart, show them
this line and, on their yes, add it to their crontab:

```
@reboot cd <primary checkout> && PATH="<folder of claude>:<folder of qbs>:<folders of the project's other tools>:$PATH" python3 -B <script> -- <their agent command> >> <a log file outside the project> 2>&1
```

Cron's own `PATH` is short, and the agents need those tools too.

It ends at once when every list is finished; remove the line after the run. In WSL
it runs when WSL next starts, which Windows does only once something opens it, and
only where cron is running.

## The app's scheduler

The Claude and ChatGPT (Codex) desktop apps can start a fresh session on a
schedule, and carry on after a restart once the app is open again. Use this where
the user wants to open and steer every session in the app, and for Codex, whose
terminal cannot start sessions.

On their word, make a local scheduled task there, every 30 minutes, in the primary
checkout without a worktree, with `/backlog-dispatch resume` as its prompt
(`$backlog-dispatch resume` in Codex) and the permission mode they pick. It names no
list, so that **Resume** leaves alone those being worked on. Unlike the loop, each
look costs a short session, and the task goes on after the finish, so whoever
finishes the last list pauses it, or tells the user to where the app has no tool for
that. A session the task started also leaves alone a list whose file changed in the
last 30 minutes: its top session may be one this app cannot see.

Have them press **Run now** once first. An app may refuse session starts in a run
the user did not begin; when it does, the loop is the way.

## In a terminal

Claude Code's own command does here what the session tools do in the desktop app.
This session's id, for `owner:`, is `$CLAUDE_CODE_SESSION_ID`.

- **Start** one from the primary checkout. Write the brief to a file first, so that
  no text from an item or a list is read by the shell:
  `claude --bg --name "Backlog <NNN>" --model <model> "$(cat <brief file>)"`.
  Add `--effort <effort>` when the row names one and, for notes outside the checkout,
  begin with `claude --add-dir "<folder>" "<folder>" --bg`, naming them as above, since that option takes every word up to
  the next one. It prints the session's id, for the row, and gives the session its own worktree
  before its first edit.
- **See which work**: `claude agents --json --all`. `status` is `busy` while a turn
  runs, and `state` is `blocked` on a question.
- **Read** the last output with `claude logs <id>`, and **message** one with the
  harness's tool for messages between sessions.
- **Archive** one with `claude stop <id>`.

A session that the loop or a scheduler started has no user in it. Keep its turn open
as **Wait** says, since `claude -p` ends with its turn, and put what you would tell
the user in the list, where they and the next session read it.
