"""Start a fresh agent on every unfinished dispatch list that nobody works on.

  restart.py [--every 10] [--quiet 30] [--after-limit 60] [--tries 3] [<list>...] -- <agent command>

Run it in the project and leave it running; ../RESTART.md says how. Times are minutes.
It adds one argument to the agent command, `/backlog-dispatch resume <list>...`, and that
command must run until the agent is done, as `claude -p` does. Without a list it watches
them all, but for those only prepared, which start when named. It stops when every list is
finished (exit 0), or when each one left is tracked by Git, so left alone, or had --tries
starts in a row without a new outcome (exit 1).
"""
import argparse
import datetime
import fcntl
import json
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import dispatch

NAME = re.compile(r"[a-z0-9]+(-[a-z0-9]+)*")
# What Claude Code and Codex print when the account has nothing left.
LIMIT = re.compile(rb"hit your [^\n]{0,60}limit", re.I)


# The exit code that a signal asked for.
asked = []


def stop(number, _):
    asked.append(128 + number)
    sys.exit(128 + number)


def go_on():
    """End here when a signal asked for it and was lost: Python drops what is raised inside a __del__."""
    if asked:
        sys.exit(asked[0])


def say(text):
    print(time.strftime("%d %b %H:%M"), text, flush=True)


def unfinished(folder, wanted):
    """The text of each unfinished list, by name. Only a plain name ever reaches the agent."""
    lists = {}
    for path in sorted(folder.glob("*.md")):
        if NAME.fullmatch(path.stem) and (not wanted or path.stem in wanted):
            text = path.read_text(encoding="utf-8", errors="replace")
            if not re.search(r"^(- )?finished:", text, re.M):
                lists[path.stem] = text
    return lists


def rows(text):
    """{item number: whether it has an outcome}, from the table whose last column is `outcome`."""
    found, table = {}, False
    for line in text.splitlines():
        cells = [c.strip() for c in re.split(r"(?<!\\)\|", line.strip())[1:-1]]
        if not cells:
            table = False
        elif cells[0] == "item":
            table = cells[-1] == "outcome"
        elif table and (number := re.match(r"\d+", cells[0])):
            found[number.group()] = bool(cells[-1])
    return found


def resets(text):
    """When the limit that stopped this list resets, as its `resets:` line says, or 0."""
    line = re.search(r"^- resets: *(.+?) *$", text, re.M)
    try:
        return datetime.datetime.fromisoformat(line.group(1)).timestamp() if line else 0
    except (ValueError, OverflowError):
        return 0


def sessions(root, agent):
    """Claude Code's sessions that are working now, those of its desktop app included."""
    claude = agent[0] if Path(agent[0]).name == "claude" else "claude"
    if not shutil.which(claude):
        return []
    listed = subprocess.run([claude, "agents", "--json"], cwd=root, stdin=subprocess.DEVNULL,
                            capture_output=True, text=True, timeout=60)
    if listed.returncode:
        raise ValueError(listed.stderr.strip()[:200])
    # An idle one still works when it waits on something of its own, such as a check. One at a
    # prompt (`waiting`) does not: with nobody there to answer, it would hold its list for ever.
    return [s for s in json.loads(listed.stdout) if s.get("pid") and s.get("status") != "waiting"
            and (s.get("status") != "idle" or s.get("state") == "working")]


def works_on(session, name, text, trees):
    """Whether this session is the list's top session or has one of its open items."""
    if any(i and re.search(rf"(?<![\w-]){re.escape(i)}(?![\w-])", text) for i in (session.get("sessionId"), session.get("id"))):
        return True
    cwd, title = Path(session.get("cwd") or "/").resolve(), session.get("name") or ""
    if not any(tree == cwd or tree in cwd.parents for tree in trees):
        return False
    if title.startswith("Dispatch:"):
        return bool(re.search(rf"(?<![\w-]){re.escape(name)}(?![\w-])", title))
    return title.startswith(("Backlog ", "Board:")) and any(
        not outcome and re.search(rf"\b{number}\b", title) for number, outcome in rows(text).items())


def start(agent, names, root):
    """Run the agent on these lists to its end. True when the account's limit ended it."""
    # A file, not a pipe: something the agent leaves running could hold a pipe open for ever.
    with tempfile.TemporaryFile() as out:
        child = subprocess.Popen([*agent, "/backlog-dispatch resume " + " ".join(names)], cwd=root,
                                 stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT)
        try:
            go_on()
            code = child.wait()
        finally:
            if child.poll() is None:
                child.terminate()
                child.wait()
        out.seek(0)
        text = out.read()
    sys.stdout.buffer.write(text.rstrip() + b"\n")
    say(f"the agent ended, exit {code}")
    return bool(LIMIT.search(text[-500:]))


def watch(root, folder, wanted, agent, every, quiet, after_limit, tries):
    had, starts, ended, said = {}, {}, {}, None
    while True:
        lists = unfinished(folder, wanted)
        # Nobody has started these. Naming one here is the user's word to start it.
        prepared = [] if wanted else [name for name, text in lists.items() if re.search(r"^- prepared:", text, re.M)]
        lists = {name: text for name, text in lists.items() if name not in prepared}
        if not lists:
            say("every list is finished" + (f"; only prepared, so not started: {', '.join(prepared)}" if prepared else ""))
            return 0
        for name, text in lists.items():
            outcomes = {n for n, outcome in rows(text).items() if outcome}
            if outcomes - had.setdefault(name, outcomes):
                starts[name] = 0
                had[name] = had[name] | outcomes
        now, wait = time.time(), every
        try:
            running = sessions(root, agent)
            trees = [Path(line[9:]).resolve() for line in subprocess.run(
                ["git", "worktree", "list", "--porcelain"], cwd=root, check=True, capture_output=True, text=True,
            ).stdout.splitlines() if line.startswith("worktree ")]
            # A list's own file or its brief. The old dispatch.md beside their folder is not among the lists.
            tracked = {path.stem for path in dispatch.tracked(root) if path.parent.name in ("dispatch", "briefs")}
        except (OSError, ValueError, subprocess.SubprocessError, dispatch.Refused) as why:
            news, free = f"cannot tell who is working, so nothing starts: {why}", []
        else:
            state, spent = {}, []
            for name, text in lists.items():
                # A top session touches its lists while it waits. A write before this loop's own agent ended is no sign.
                touched = (folder / f"{name}.md").stat().st_mtime
                if name in tracked:
                    state[name] = "Git tracks it or its brief, so it is left alone"
                    spent.append(name)
                elif touched > max(now - quiet, ended.get(name, 0)) or any(works_on(s, name, text, trees) for s in running):
                    state[name] = "someone is on it"
                elif resets(text) > now:
                    state[name] = "waits for the limit"
                elif starts.get(name, 0) >= tries:
                    state[name] = f"{tries} starts without a new outcome"
                    spent.append(name)
                else:
                    state[name] = "nobody is on it"
            free = [name for name, what in state.items() if what == "nobody is on it"]
            news = "; ".join(f"{name}: {what}" for name, what in state.items())
            if len(spent) == len(lists):
                say(f"stopping. {news}")
                return 1
        if news != said:
            say(news)
        said = None if free else news
        go_on()
        if free:
            limited = start(agent, free, root)
            for name in free:
                ended[name] = time.time()
                starts[name] = starts.get(name, 0) + (not limited)
            if limited:
                say(f"the account's limit is used up; next try in {after_limit / 60:g} minutes")
                wait = after_limit
        go_on()
        time.sleep(wait)


def main(argv):
    at = argv.index("--") if "--" in argv else len(argv)
    ours, agent = argv[:at], argv[at + 1:]
    options = argparse.ArgumentParser(usage=__doc__)
    options.add_argument("lists", nargs="*")
    for name, minutes in (("--every", 10), ("--quiet", 30), ("--after-limit", 60)):
        options.add_argument(name, type=float, default=minutes)
    options.add_argument("--tries", type=int, default=3)
    got = options.parse_args(ours)
    if not agent:
        options.error("give the agent command after `--`; its permission mode is yours to choose")
    if not shutil.which(agent[0]):
        options.error(f"no command {agent[0]}")
    root = dispatch.primary()
    folder = dispatch.notes(root, "backlog") / "dispatch"
    missing = [name for name in got.lists if not NAME.fullmatch(name) or not (folder / f"{name}.md").is_file()]
    if missing or not folder.is_dir():
        options.error(f"no such list: {', '.join(missing) or folder}")
    lock = os.open(folder, os.O_RDONLY)  # held until this process ends, however it ends
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        sys.exit("another restart.py watches this project already")
    for number in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(number, stop)
    # go_on ends it then, so there is nothing to tell.
    sys.unraisablehook = lambda lost: lost.exc_type is SystemExit or sys.__unraisablehook__(lost)
    return watch(root, folder, got.lists, agent, got.every * 60, got.quiet * 60, got.after_limit * 60, got.tries)


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except dispatch.Refused as why:
        sys.exit(f"{why}")
    except KeyboardInterrupt:
        sys.exit(130)
