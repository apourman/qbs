"""Self-check with a stand-in agent in throwaway projects: python3 test_restart.py"""
import sys
sys.dont_write_bytecode = True  # keep __pycache__ out of the skill folder, which ships embedded
import json
import os
import signal
import subprocess
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

SCRIPT = Path(__file__).with_name("restart.py")
LIST = """# Backlog dispatch: {0}

- owner: top-1
{1}
| item | session | needs | outcome |
| --- | --- | --- | --- |
| 012 (Opus) | Backlog 012: One (s-12) | a \\| b | {2} |
| 015 | Backlog 015: Two (s-15) | | |
"""
# Stand in for the agent and for `claude agents --json`. The agent notes its arguments, then does what $DO says.
AGENT = '#!/bin/sh\nprintf "%s\\n" "$#|$*" >> "$RUNS"\neval "$DO"\n'
CLAUDE = '#!/bin/sh\n[ "$*" = "agents --json" ] || exit 9\ncat "$SESSIONS"\n'

# Stand in for qbs: from before `qbs notes`, or with $NOTES one that knows them there.
QBS = '#!/bin/sh\n[ -n "$NOTES" ] && echo "$NOTES/$2" && exit\necho "qbs: unknown command \\"notes\\"" >&2\nexit 1\n'


class Project:
    def __init__(self, folder):
        self.root = Path(folder).resolve() / "repo"
        self.dispatch = self.root / ".backlog/dispatch"
        self.dispatch.mkdir(parents=True)
        self.runs, self.sessions = self.root.parent / "runs", self.root.parent / "sessions"
        self.runs.touch()
        self.working()
        tools = self.root.parent / "bin"
        tools.mkdir()
        for name, text in (("agent", AGENT), ("claude", CLAUDE), ("qbs", QBS)):
            (tools / name).write_text(text)
            (tools / name).chmod(0o755)
        # Its own claude comes first, so the real one is never asked. No GIT_DIR from a hook either.
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | {
            "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull,
            "PATH": f"{tools}:{os.environ['PATH']}", "RUNS": str(self.runs), "SESSIONS": str(self.sessions), "DO": ""}
        subprocess.run(["git", "init", "-q", self.root], env=self.env, check=True)

    def list(self, name="crash", line="", outcome="", age=3600):
        path = self.dispatch / f"{name}.md"
        path.write_text(LIST.format(name, line, outcome))
        os.utime(path, (time.time() - age,) * 2)
        return path

    def working(self, **session):
        self.sessions.write_text(json.dumps([{"pid": 1, "cwd": str(self.root), "status": "busy"} | session] if session else []))

    def open(self, *args, do="", agent=("agent", "--mode", "mine")):
        # Looks 0.03 s apart; a list counts as touched for 1 minute.
        return subprocess.Popen([sys.executable, "-B", SCRIPT, "--every", "0.0005", "--quiet", "1", *args, "--", *agent],
                                cwd=self.root, env=self.env | {"DO": do}, text=True,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT)

    def run(self, *args, **more):
        loop = self.open(*args, **more)
        out = loop.communicate(timeout=60)[0]
        assert "Traceback" not in out, out
        return loop.returncode, out

    def waits(self, saying, starts=0, **more):
        """Check that it says this and then, some looks later, has started nothing more."""
        loop, out = self.open(**more), ""
        while saying not in out:
            line = loop.stdout.readline()
            assert line, out
            out += line
        time.sleep(0.3)
        assert loop.poll() is None, out + loop.communicate()[0]
        loop.send_signal(signal.SIGTERM)
        assert "Traceback" not in loop.communicate(timeout=30)[0]
        assert len(self.started()) == starts, (self.started(), out)

    def started(self):
        return self.runs.read_text().splitlines()


FINISH = 'for f in .backlog/dispatch/*.md; do echo "- finished: 2026-01-01" >> "$f"; done'


def test_starts_an_unattended_list_until_it_is_finished(p):
    p.list()
    p.list("area-client")
    p.list("old", "- finished: 2026-01-01\n")
    code, out = p.run(do=FINISH)
    assert code == 0 and "every list is finished" in out, out
    # The user's own arguments, then one more, whatever the number of lists.
    assert p.started() == ["3|--mode mine /backlog-dispatch resume area-client crash"], p.started()


def test_watches_only_the_named_list(p):
    p.list()
    p.list("other")
    code, out = p.run("crash", do=FINISH)
    assert code == 0 and p.started() == ["3|--mode mine /backlog-dispatch resume crash"], out
    assert p.run("nope")[0] == 2 and p.run("../crash")[0] == 2


def test_starts_a_prepared_list_only_by_name(p):
    p.list("later", "- prepared: 2026-01-01\n")
    code, out = p.run(do=FINISH)
    assert code == 0 and not p.started() and "only prepared, so not started: later" in out, out
    p.list()
    assert p.run(do='echo "- finished: 2026-01-01" >> .backlog/dispatch/crash.md')[0] == 0
    assert p.started() == ["3|--mode mine /backlog-dispatch resume crash"], p.started()
    assert p.run("later", do=FINISH)[0] == 0
    assert p.started()[1:] == ["3|--mode mine /backlog-dispatch resume later"], p.started()


def test_leaves_a_list_someone_works_on(p):
    tree = p.root.parent / "tree"
    git = ["git", "-C", p.root, "-c", "user.name=t", "-c", "user.email=t@example.com"]
    subprocess.run([*git, "commit", "-q", "--allow-empty", "-m", "start"], env=p.env, check=True)
    subprocess.run([*git, "worktree", "add", "-q", tree], env=p.env, check=True, capture_output=True)
    p.list()
    for session in (
        {"sessionId": "top-1", "cwd": "/elsewhere"},                      # its owner
        {"id": "s-15"},                                                   # an item session
        {"name": "Dispatch: other, crash (015)"},                         # a top session known by its title
        {"name": "Backlog 015: Two", "cwd": str(tree)},                   # an item session known by its title
        {"name": "Board: 012, 015"},                                      # a meeting for it
        {"sessionId": "top-1", "status": "idle", "state": "working"},     # between two steps
    ):
        p.working(**session)
        p.waits("crash: someone is on it")


# Delivers SIGTERM while a __del__ runs, where Python drops what the handler raises.
INTERRUPT = """import os, runpy, signal, subprocess, sys
destroy, script = subprocess.Popen.__del__, sys.argv.pop(1)
def interrupted(self, *args, **kwargs):
    if signal.getsignal(signal.SIGTERM) != signal.SIG_DFL:  # the script listens by now
        subprocess.Popen.__del__ = destroy
        os.kill(os.getpid(), signal.SIGTERM)
    destroy(self, *args, **kwargs)
subprocess.Popen.__del__ = interrupted
sys.path.insert(0, os.path.dirname(script))
sys.argv[0] = script
runpy.run_path(script, run_name="__main__")
"""


def test_ends_when_the_signal_arrives_where_it_cannot_be_raised(p):
    p.list()
    p.working(sessionId="top-1")
    command = [sys.executable, "-B", "-c", INTERRUPT, SCRIPT, "--every", "0.0005", "--quiet", "1", "--", "agent"]
    loop = subprocess.run(command, cwd=p.root, env=p.env, text=True, timeout=60,
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    assert loop.returncode == 128 + signal.SIGTERM and "Traceback" not in loop.stdout, (loop.returncode, loop.stdout)
    assert not p.started(), p.started()


def test_other_sessions_are_not_on_it(p):
    for session in (
        {"sessionId": "top-1", "status": "idle"},                         # its turn is over
        {"id": "s-15", "status": "waiting"},                              # at a prompt nobody answers
        {"sessionId": "top-1", "pid": None, "state": "working"},          # its process is gone
        {"name": "Dispatch: crash-2 (015)"},                              # another list
        {"name": "Backlog 015: Two", "cwd": "/elsewhere"},                # another project
        {"name": "Backlog 012: One"},                                     # an item that has its outcome
        {"name": "a chat about crash"},
    ):
        p.runs.write_text("")
        p.list(outcome="shipped")
        p.working(**session)
        code, out = p.run(do=FINISH)
        assert code == 0 and len(p.started()) == 1, (session, out)


def test_asks_the_claude_it_was_given(p):
    """Cron's PATH may lack claude, while the command names it in full."""
    p.list()
    p.working(sessionId="top-1")
    claude = p.root.parent / "bin/claude"
    p.env["PATH"] = "/usr/bin:/bin"
    p.waits("crash: someone is on it", agent=(str(claude), "-p"))


def test_leaves_a_list_touched_just_now(p):
    p.list(age=0)
    p.waits("someone is on it", do=FINISH)


def test_starts_nothing_when_it_cannot_tell(p):
    p.list()
    p.sessions.write_text("not json")
    p.waits("cannot tell who is working", do=FINISH)


def test_leaves_a_list_git_tracks(p):
    p.list()
    p.list("theirs")
    p.list("half")
    (p.dispatch / "briefs").mkdir()
    (p.dispatch / "briefs/half.md").touch()
    subprocess.run(["git", "-C", p.root, "add", ".backlog/dispatch/theirs.md", ".backlog/dispatch/briefs/half.md"],
                   env=p.env, check=True)
    code, out = p.run(do='echo "- finished: 2026-01-01" >> .backlog/dispatch/crash.md')
    assert code == 1 and "theirs: Git tracks it" in out and "half: Git tracks it" in out, out
    assert p.started() == ["3|--mode mine /backlog-dispatch resume crash"], p.started()
    code, out = p.run("theirs", do=FINISH)  # named, too
    assert code == 1 and "theirs: Git tracks it" in out and len(p.started()) == 1, out


def test_lists_outside_the_code(p):
    notes = p.root.parent / "notes"
    notes.mkdir()
    (p.root / ".backlog").rename(notes / "backlog")
    p.dispatch, p.env["NOTES"] = notes / "backlog/dispatch", str(notes)
    p.list()
    code, out = p.run(do=FINISH.replace(".backlog", '"$NOTES"/backlog'))
    assert code == 0 and p.started() == ["3|--mode mine /backlog-dispatch resume crash"], out
    assert p.run("nope")[0] == 2


def test_a_list_with_ids_alone(p):
    path = p.list()
    path.write_text(path.read_text().replace("Backlog 015: Two (s-15)", "s-15"))
    p.working(id="s-15")
    p.waits("crash: someone is on it")


def test_stops_after_starts_without_a_new_outcome(p):
    p.list()
    code, out = p.run(do="echo tried; touch .backlog/dispatch/crash.md")
    assert code == 1 and "stopping. crash: 3 starts without a new outcome" in out, out
    assert len(p.started()) == 3 and out.count("tried\n") == 3, out


def test_a_new_outcome_starts_the_count_again(p):
    path = p.list()
    # The second start fills 012. The same outcome, cleared and filled again, is not a new one.
    do = f'''n=$(wc -l < "$RUNS"); f="{path}"
        [ $n = 2 ] && sed -i "s/b |  |/b | shipped |/" "$f"
        [ $n = 3 ] && sed -i "s/shipped//" "$f"
        [ $n = 4 ] && sed -i "s/b |  |/b | shipped |/" "$f"; true'''
    code, out = p.run(do=do)
    assert code == 1 and len(p.started()) == 5, (p.started(), out, path.read_text())


def test_a_used_up_limit_waits_and_is_no_try(p):
    p.list()
    do = '''[ $(wc -l < "$RUNS") -gt 5 ] && { %s; exit; }; echo "You've hit your session limit · resets 3:45pm"; exit 1''' % FINISH
    code, out = p.run("--after-limit", "0.001", do=do)
    assert code == 0 and len(p.started()) == 6 and "limit is used up" in out, out
    p.runs.write_text("")
    p.list()
    p.waits("next try in 60 minutes", starts=1, do="echo \"You've hit your usage limit. Try again later.\"")


def test_waits_for_the_reset_the_list_names(p):
    p.list(line="- resets: 2999-01-01 10:00\n")
    p.waits("crash: waits for the limit", do=FINISH)
    for line in ("- resets: 2020-01-01 10:00\n", "- resets: $(touch pwned)\n"):
        p.runs.write_text("")
        p.list(line=line)
        assert p.run(do=FINISH)[0] == 0 and len(p.started()) == 1
    assert not (p.root / "pwned").exists()


def test_one_loop_at_a_time(p):
    p.list()
    first = p.open(do="sleep 30")
    while not p.started():
        assert first.poll() is None, first.communicate()[0]
        time.sleep(0.02)
    code, out = p.run()
    assert code == 1 and "another restart.py watches this project" in out, out
    # Stopping it stops its agent, and lets the next one in.
    first.send_signal(signal.SIGTERM)
    assert first.wait(timeout=10) == 128 + signal.SIGTERM
    assert p.run(do=FINISH)[0] == 0 and len(p.started()) == 2


def test_nothing_from_a_list_reaches_the_command(p):
    for name in ("a; touch pwned", "--dangerously-skip-permissions", "$(touch pwned)", "UPPER"):
        p.list(name)
    assert p.run(do=FINISH) [0] == 0 and not p.started()
    p.list(line="- owner: $(touch pwned); --dangerously-skip-permissions\n", outcome="`touch pwned`")
    assert p.run(do=FINISH)[0] == 0
    assert p.started() == ["3|--mode mine /backlog-dispatch resume crash"], p.started()
    assert not (p.root / "pwned").exists()


def test_the_agent_command_is_the_users_to_give(p):
    p.list()
    code, out = p.run(agent=())
    assert code == 2 and "permission mode is yours to choose" in out, out
    assert p.run(agent=("no-such-agent",))[0] == 2


def check(name):
    with tempfile.TemporaryDirectory() as folder:
        globals()[name](Project(folder))
    return name


if __name__ == "__main__":
    with ThreadPoolExecutor(4) as pool:  # each waits more than it works
        for name in pool.map(check, [name for name in globals() if name.startswith("test_")]):
            print("ok", name)
