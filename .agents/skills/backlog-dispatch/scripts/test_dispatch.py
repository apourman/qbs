"""Self-check on throwaway repositories: python3 test_dispatch.py"""
import sys
sys.dont_write_bytecode = True  # keep __pycache__ out of the skill folder, which ships embedded
import os
import shutil
import subprocess
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).with_name("dispatch.py")
# No GIT_DIR from a hook, and nobody's own settings or signing.
ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | {
    "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
    "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"}
ITEM = "---\ntitle: {0}\nkind: bug\nstatus: {1}\ncreated: 2026-01-01\n---\n\n{0} text.\n"


# Stands in for qbs: from before `qbs notes` or, with $NOTES, one that knows them there. $QBS is a failure's words.
STAND_IN = '''#!/bin/sh
[ "$1" = notes ] || exit 9
[ -z "$QBS" ] || { echo "$QBS" >&2; exit 1; }
[ -n "$NOTES" ] || { echo 'qbs: unknown command "notes"' >&2; exit 1; }
echo "$NOTES/$2"
'''


def git(at, *args):
    return subprocess.run(["git", "-C", at, *args], env=ENV, check=True, capture_output=True, text=True).stdout.strip()


def run(repo, *args, given=""):
    done = subprocess.run([sys.executable, "-B", SCRIPT, *map(str, args)], cwd=repo, env=ENV, input=given,
                          capture_output=True, text=True)
    assert "Traceback" not in done.stderr, done.stderr
    return done.returncode, done.stdout + done.stderr


def apply(repo, edits, *own):
    closing = repo.parent / "closing.md"
    closing.write_text(edits)
    code, out = run(repo, "apply", closing, *own)
    assert closing.exists() == bool(code), out  # gone only once it is applied
    return code, out


def make(folder):
    tools = Path(folder).resolve() / "bin"
    tools.mkdir()
    (tools / "qbs").write_text(STAND_IN)
    (tools / "qbs").chmod(0o755)
    ENV.update(PATH=f"{tools}{os.pathsep}{os.environ['PATH']}", NOTES="", QBS="")
    repo = Path(folder).resolve() / "repo"
    items = repo / ".backlog/items"
    items.mkdir(parents=True)
    git(repo, "init", "-q", "-b", "next")
    (repo / ".gitignore").write_text("/.backlog/\n/.research/\n.env\nnode_modules/\n")
    git(repo, "add", ".")
    git(repo, "commit", "-qm", "start")
    (items / "001-first.md").write_text(ITEM.format("First", "doing"))
    (items / "002-second.md").write_text(ITEM.format("Second", "open"))
    return repo, items


def files(repo):
    return {p: p.read_bytes() for p in repo.rglob("*") if p.is_file() and ".git" not in p.parts}


def test_apply(repo, items):
    (repo / ".research").mkdir()  # an older qbs writes a kind only where it is
    closing = repo / ".backlog/closing.md"
    edits = """\
=== status 001 done
=== append 001
## Findings (2026-01-02)

```
=======
```
Logged Backlog <log:next>.
=== replace 001
First text.
=== with
First text, corrected.
=== create .research/first/notes.md
# Notes
=== log next
---
title: "What's next?"
status: open
---

After Backlog 001.
"""
    closing.write_text(edits)
    code, out = run(repo, "apply", closing, "001")
    assert code == 0, out
    first = (items / "001-first.md").read_text()
    assert first == ("---\ntitle: First\nkind: bug\nstatus: done\ncreated: 2026-01-01\n---\n\nFirst text, corrected.\n\n"
                     "## Findings (2026-01-02)\n\n```\n=======\n```\nLogged Backlog 003.\n"), first
    assert (repo / ".research/first/notes.md").read_text() == "# Notes\n"
    assert (items / "003-what-s-next.md").read_text().endswith("After Backlog 001.\n")
    assert "status doing -> done" in out and "003-what-s-next.md: logged" in out, out
    assert not closing.exists() and not list(items.glob(".*"))

    # Windows line ends stay.
    (items / "002-second.md").write_bytes(ITEM.format("Second", "open").replace("\n", "\r\n").encode())
    assert apply(repo, "=== append 002\nSee Backlog 001.\n", "001")[0] == 0
    second = (items / "002-second.md").read_bytes()
    assert second.endswith(b"\r\nSee Backlog 001.\r\n") and second.count(b"\n") == second.count(b"\r\n")

    # Lines can be cut, and new lines found elsewhere do not stand in for the old ones.
    assert apply(repo, "=== replace 001\nFirst text, corrected.\n=== with\n", "001")[0] == 0
    assert "First text" not in (items / "001-first.md").read_text()

    # A number another session is claiming is passed over.
    (items / ".004.claim").touch()
    code, out = apply(repo, "=== log a\n---\ntitle: A\nstatus: open\n---\n", "001")
    assert code == 0 and (items / "005-a.md").exists(), out
    (items / ".004.claim").unlink()


def test_apply_byte_order_mark(repo, items):
    """Some Windows editors start a file with one, and end its lines with CRLF."""
    second = items / "002-second.md"
    was = b"\xef\xbb\xbf" + ITEM.format("Second", "open").replace("\n", "\r\n").encode()
    second.write_bytes(was)
    # Not worked by this session, so no edit changes its header.
    for edit in ("=== replace 002\nstatus: open\n=== with\nstatus: done\n",
                 "=== replace 002\n---\ntitle: Second\n=== with\n---\ntitle: Other\n"):
        code, out = apply(repo, edit, "001")
        assert code == 1 and "frontmatter would change" in out and second.read_bytes() == was, out
    # The closing file may start with one too.
    code, out = apply(repo, "\ufeff=== append 002\nSee Backlog 001.\n", "001")
    assert code == 0 and second.read_bytes() == was + b"\r\nSee Backlog 001.\r\n", out
    code, out = apply(repo, "=== status 002 doing\n", "002")
    was = was.replace(b"status: open", b"status: doing")
    assert code == 0 and second.read_bytes() == was + b"\r\nSee Backlog 001.\r\n", out


def test_apply_reads_a_header_as_qbs_does(repo, items):
    """For qbs, a line that only starts with --- ends one too."""
    second = items / "002-second.md"
    second.write_text(ITEM.format("Second", "open").replace("01\n---\n", "01\n--- \n"))
    code, out = apply(repo, "=== replace 002\nstatus: open\n=== with\nstatus: done\n", "001")
    assert code == 1 and "frontmatter would change" in out, out
    assert apply(repo, "=== status 002 done\n", "002")[0] == 0 and "status: done\n" in second.read_text()


def test_apply_refuses(repo, items, outside):
    (repo / ".backlog/dispatch").mkdir()
    (repo / ".backlog/dispatch/run.md").write_text("- rule\n")
    (repo / ".research").mkdir()
    (repo / ".specs").mkdir()
    (repo / ".research/out").symlink_to(outside)
    (repo / ".research/note.md").symlink_to(outside / "note.md")
    (outside / "note.md").write_text("theirs\n")
    (repo / ".research/board.md").write_text("# Meeting\nDecided by the board for the user\n")
    (repo / ".research/items").mkdir()
    (repo / ".research/items/board.md").write_text("# Meeting\nDecided by the board for the user\n")
    (items / "001-first.md").write_text(ITEM.format("First", "doing") + "Twice.\nTwice.\n")
    (items / "003-third.md").write_text(ITEM.format("Third", "dropped"))
    (items / "3d-notes.md").write_text("not an item\n")
    before = files(repo)
    good = "=== append 001\nFits.\n"
    for edit, why in {
        "=== create ../x.md\nx": "not below",
        "=== create README.md\nx": "not below",
        "=== create /etc/x\nx": "not below",
        "=== create .backlog/../x.md\nx": "not a plain path",
        "=== create .research/a/.git/config\nx": "not a plain path",
        "=== create .backlog/dispatch/new.md\nx": "only the top session",
        "=== append .backlog/Dispatch/run.md\nx": "only the top session",
        "=== create .backlog/dispatch.md\nx": "only the top session",
        "=== replace .backlog/Items/002-second.md\nstatus: open\n=== with\nstatus: done": "the folder is",
        "=== append .research/board.md\n- Allows: more": "a board's decision",
        "=== append .research/items/board.md\n- Allows: more": "a board's decision",
        "=== append .backlog/items/3d-notes.md\nDecided by the board for the user": "a board's decision",
        "=== create .specs/items/new.md\nDecided by the board for the user": "a board's decision",
        "=== create .research/new.md\nDecided by the board for the user": "a board's decision",
        "=== create .research/out/x.md\nx": "goes through a link",
        "=== append .research/note.md\nx": "goes through a link",
        "=== create .backlog/items/009-x.md\nx": "`log` edit",
        "=== create .backlog/items\nx": "not a file",
        "=== status 002 done": "not an item this session worked",
        "=== replace 002\nstatus: open\n=== with\nstatus: done": "frontmatter would change",
        "=== status 001 shipped": "takes one of",
        "=== status 009 done": "0 files have that number",
        "=== replace 001\nNot there.\n=== with\nx": "0 times",
        "=== replace 001\nTwice.\n=== with\nx": "2 times",
        "=== status 003 done": "is dropped by now",
        "=== append 001\nBacklog <log:typo>": "no `log` edit is called typo",
        "=== create .research/n\nx\n=== create .research/n/x.md\nx": "below another file",
        "=== create .research/board.md\nx": "is there already",
        "=== append 001": "has no text",
        "=== log a\nno frontmatter": "needs frontmatter",
        "=== log a\n---\ntitle: A\nstatus: done\n---": "needs frontmatter",
        "=== with\nx": "belongs right after",
        "=== delete 001": "no edit is called",
    }.items():
        code, out = apply(repo, good + edit + "\n", "001", "003")
        assert code == 1 and why in out, (edit, out)
        assert files(repo) == before and not list(items.glob(".*")), edit
    assert (outside / "note.md").read_text() == "theirs\n" and len(list(outside.iterdir())) == 1
    assert apply(repo, "hello\n" + good, "001")[0] == 1


def test_apply_refuses_what_came_with_the_project(repo, items, outside):
    lists = repo / ".backlog/dispatch"
    lists.mkdir()
    (lists / "run.md").write_text("- rule\n")
    (outside / "run.md").write_text("theirs\n")
    (repo / ".research").mkdir()

    def refuses(edit, why):
        before = files(repo)
        code, out = apply(repo, edit + "\n", "001")
        assert code == 1 and why in out, (edit, out)
        assert files(repo) == before and (outside / "run.md").read_text() == "theirs\n", edit

    # The user may link a shared folder anywhere but to the lists. The project may not link one.
    specs = repo / ".specs"
    specs.symlink_to(outside)
    assert apply(repo, "=== append .specs/run.md\nmine", "001")[0] == 0
    (outside / "run.md").write_text("theirs\n")
    git(repo, "add", "-f", ".specs")
    refuses("=== append .specs/run.md\nx", "Git tracks the link .specs")
    git(repo, "rm", "-q", "--cached", ".specs")
    for to, name in (".backlog/dispatch", "run.md"), (".backlog/dispatch", "new.md"), (".backlog", "dispatch/run.md"):
        specs.unlink()
        specs.symlink_to(to)
        refuses(f"=== {'create' if name == 'new.md' else 'append'} .specs/{name}\nx", "only the top session")

    # The lists under another name, where a link leads: one list, the briefs, all of them, a folder not there yet.
    (lists / "run.md").rename(repo / ".research/run.md")
    (lists / "run.md").symlink_to("../../.research/run.md")
    refuses("=== append .research/run.md\nx", "only the top session")
    (repo / ".research/briefs").mkdir()
    (repo / ".research/briefs/run.md").write_text("- rule\n")
    (lists / "briefs").symlink_to("../../.research/briefs")
    refuses("=== append .research/briefs/run.md\nx", "only the top session")
    refuses("=== create .research/briefs/new.md\nx", "only the top session")
    (lists / "run.md").unlink()
    (lists / "run.md").write_text("- rule\n")
    lists.rename(repo / ".research/x")
    lists.symlink_to("../.research/x")
    refuses("=== append .research/x/run.md\nx", "only the top session")
    refuses("=== create .research/x/new.md\nx", "only the top session")
    (lists / "loop.md").symlink_to("loop.md")
    apply(repo, "=== create .research/new.md\nx", "001")  # refused by Python 3.12, taken by 3.13: no traceback either way
    lists.unlink()
    lists.symlink_to("../.research/later")
    refuses("=== create .research/later/run.md\nx", "only the top session")
    assert apply(repo, "=== create .research/other/run.md\nx", "001")[0] == 0

    closing = repo / ".backlog/closing.md"
    closing.write_text("=== append 001\nx\n")
    git(repo, "update-index", "--add", "--cacheinfo", "100644," + git(repo, "hash-object", "-w", closing) + ",.backlog/Closing.md")
    link = outside / "closing.md"
    link.symlink_to(closing)
    before = files(repo)
    for source in closing, link:
        code, out = run(repo, "apply", source, "001")
        assert code == 1 and "Git tracks it" in out and files(repo) == before, out


def test_apply_runs_git_in_no_folder_of_the_project(repo, items):
    """A folder can pass for a repository, with settings that name commands to run."""
    backlog = repo / ".backlog"
    for folder in "objects", "refs":
        (backlog / folder).mkdir()
    (backlog / "HEAD").write_text("ref: refs/heads/next\n")
    (backlog / "config").write_text('[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tworktree = .\n\tfsmonitor = "touch ran; false"\n')
    closing = backlog / "closing.md"
    closing.write_text("=== append 001\nx\n")
    code, out = run(repo, "apply", closing, "001")
    assert code == 0 and not list(repo.rglob("ran")), out


def test_apply_passes_over_a_huge_number(repo, items):
    (items / "99999999999999999999-huge.md").write_text(ITEM.format("Huge", "open"))
    code, out = apply(repo, "=== log a\n---\ntitle: New\nstatus: open\n---\n", "001")
    assert code == 0 and "003-new.md: logged" in out, out


def test_brief_example(repo, items):
    """The example in BRIEF.md, which sessions copy, is one that apply takes."""
    brief = SCRIPT.parent.parent.joinpath("BRIEF.md").read_text()
    example = "".join(line[4:] or "\n" for line in brief[brief.index("    === status"):].splitlines(True)
                      if line.startswith("    ") or line == "\n")
    (items / "012-arrow.md").write_text(ITEM.format("Arrow", "doing"))
    (repo / ".specs/chat").mkdir(parents=True)
    (repo / ".research").mkdir()
    (repo / ".specs/chat/spec.md").write_text("the old lines, whole and there exactly once\n")
    code, out = apply(repo, example, "012")
    assert code == 0 and "013-the-app-starts-slowly-on-a-cold-cache.md: logged" in out, out
    assert "The rest is Backlog 013." in (items / "012-arrow.md").read_text()


def test_row(repo, items):
    path = repo / ".backlog/dispatch/run.md"
    path.parent.mkdir(exist_ok=True)
    path.write_text("| item | session | needs | outcome |\n| --- | --- | --- | --- |\n"
                    "| 001 | | a \\| b | |\n| 002 (Opus), after 001 | | | |\n\n- 001 | not a row\n")
    assert run(repo, "row", "run", "001", "002", "session", "local_1-a")[0] == 0
    # Text from elsewhere comes in without the shell reading it.
    said = "came back: `x` $(y) \"é\" |\n  needs a spec\n"
    assert run(repo, "row", "run", "002", "outcome", "-", given=said)[0] == 0
    want = ("| item | session | needs | outcome |\n| --- | --- | --- | --- |\n"
            "| 001 | local_1-a | a \\| b | |\n| 002 (Opus), after 001 | local_1-a | | came back: `x` $(y) \"é\" \\| needs a spec |\n\n- 001 | not a row\n")
    assert path.read_text() == want, path.read_text()
    for args, why in ((("002", "outcome", "failed"), "already"), (("003", "outcome", "x"), "0 rows"),
                      (("001", "session", "Backlog 001: First (local_1-a)"), "id alone"),
                      (("001", "outcome", "-"), "no text"), (("001", "model", "sonnet"), "no model column"), (("session", "x"), "dispatch.py row")):
        code, out = run(repo, "row", "run", *args)
        assert code == 1 and why in out, out
    assert path.read_text() == want


def test_tracked(repo, items, outside):
    lists = repo / ".backlog/dispatch"
    (lists / "briefs").mkdir(parents=True)
    for name in ("mine", "theirs", "briefs/mine", "briefs/theirs"):
        (lists / f"{name}.md").write_text("- rule\n")
    (repo / ".backlog/dispatch.md").write_text("- rule\n")

    def tracked():
        code, out = run(repo, "tracked")
        assert code == 0, out
        return out.splitlines()

    assert tracked() == []
    git(repo, "add", "-f", ".backlog/dispatch/theirs.md", ".backlog/dispatch/briefs/theirs.md", ".backlog/dispatch.md")
    assert tracked() == [".backlog/dispatch.md", ".backlog/dispatch/theirs.md", ".backlog/dispatch/briefs/theirs.md"]
    git(repo, "rm", "-q", "--cached", "-r", ".backlog")
    assert tracked() == []

    # Tracked under another name, through a link to it.
    (repo / ".backlog").rename(repo / "notes")
    (repo / ".backlog").symlink_to("notes")
    git(repo, "add", "notes/dispatch/theirs.md")
    assert tracked() == [".backlog/dispatch/theirs.md"]
    git(repo, "rm", "-q", "--cached", "notes/dispatch/theirs.md")

    # Through a link that Git tracks, to files it does not.
    git(repo, "add", "-f", ".backlog")
    assert len(tracked()) == 5
    git(repo, "rm", "-q", "--cached", ".backlog")

    # In a submodule. The user's own notes, kept in a repository outside the project, are theirs.
    git(repo / "notes", "init", "-q")
    git(repo / "notes", "add", ".")
    git(repo / "notes", "commit", "-qm", "notes")
    assert tracked() == []
    git(repo, "add", "notes")
    assert len(tracked()) == 5
    git(repo, "update-index", "--force-remove", "notes")
    (repo / "notes").rename(outside / "notes")
    (repo / ".backlog").unlink()
    (repo / ".backlog").symlink_to(outside / "notes")
    assert tracked() == []


def test_notes_outside_the_code(repo, items, outside):
    """Where the code has no notes, everything lands in the folder that qbs names, and is as safe there."""
    home = outside / "home"
    home.mkdir()
    (repo / ".backlog").rename(home / "backlog")
    ENV["NOTES"] = str(home)
    lists = home / "backlog/dispatch"
    (lists / "briefs").mkdir(parents=True)
    (lists / "run.md").write_text("| item | session | outcome |\n| --- | --- | --- |\n| 001 | | |\n")
    (lists / "briefs/run.md").write_text("- rule\n")

    # Named by kind or, as an older brief has it, with a dot. A kind's folder can be made on the way.
    closing = repo / ".closing.md"
    closing.write_text("=== status 001 done\n=== create specs/chat/spec.md\n# Chat\n=== create .research/chat/a.md\n# A\n"
                       "=== log next\n---\ntitle: Next\nstatus: open\n---\n")
    code, out = run(repo, "apply", closing, "001")
    assert code == 0 and not closing.exists(), out
    assert "status: done" in (home / "backlog/items/001-first.md").read_text() and (home / "backlog/items/003-next.md").exists()
    assert (home / "specs/chat/spec.md").read_text() == "# Chat\n" and (home / "research/chat/a.md").exists()
    assert run(repo, "row", "run", "001", "outcome", "shipped")[0] == 0 and "| shipped |" in (lists / "run.md").read_text()

    (home / "research/out").symlink_to(repo)
    (home / "artifacts").symlink_to(lists)
    for edit, why in (("append backlog/dispatch/run.md", "only the top session"), ("append artifacts/run.md", "only the top session"),
                      ("create research/out/x.md", "goes through a link"), ("create research/../x.md", "not a plain path")):
        before = files(home)
        code, out = apply(repo, f"=== {edit}\nx\n", "001")
        assert code == 1 and why in out and files(home) == before, (edit, out)

    # Lists the user's own notes repository tracks are theirs. What the project's repository tracks came with it.
    git(home, "init", "-q")
    git(home, "add", "backlog")
    assert run(repo, "tracked") == (0, "")
    closing.write_text("=== append 001\nx\n")
    git(repo, "add", "-f", ".closing.md")
    code, out = run(repo, "apply", closing, "001")
    assert code == 1 and "Git tracks it" in out, out
    git(repo, "rm", "-q", "--cached", "-f", ".closing.md")

    # A note in a worktree is saved once the notes folder has it, and only by the same text.
    tree = repo / ".claude/worktrees/w"
    git(repo, "worktree", "add", "-qb", "feat/w", tree)
    (tree / ".research/w").mkdir(parents=True)
    (tree / ".research/w/note.md").write_text("mine")
    for there, why in ((None, "lacks its .research/w/note.md"), ("theirs", "its .research/w/note.md differs"), ("mine", "")):
        if there:
            (home / "research/w").mkdir(exist_ok=True)
            (home / "research/w/note.md").write_text(there)
        code, out = run(repo, "remove", tree, git(repo, "rev-parse", "HEAD"))
        assert code == bool(why) and why in out and tree.exists() == bool(why), out

    # A list the project brings makes qbs name the folder in the code, and one there is named as before.
    (repo / ".backlog/dispatch").mkdir(parents=True)
    (repo / ".backlog/dispatch/theirs.md").write_text("- rule\n")
    git(repo, "add", "-f", ".backlog/dispatch/theirs.md")
    ENV["NOTES"] = ""
    assert run(repo, "tracked") == (0, ".backlog/dispatch/theirs.md\n")
    # A notes folder inside the code is the project's when its Git says so.
    (repo / ".backlog").rename(repo / "backlog")
    git(repo, "add", "backlog")
    ENV["NOTES"] = str(repo)
    assert run(repo, "tracked") == (0, "backlog/dispatch/theirs.md\n")


def test_nothing_is_guessed_without_an_answer(repo, items):
    ENV["QBS"] = "qbs: no notes for here; run qbs init first"
    for args in ("tracked",), ("row", "run", "001", "outcome", "x"):
        code, out = run(repo, *args)
        assert code == 1 and "run qbs init first" in out, out
    ENV["QBS"] = ""
    (repo / ".backlog").rename(repo.parent / "elsewhere")
    code, out = run(repo, "tracked")
    assert code == 1 and "qbs is missing or too old" in out, out
    # A computer without qbs: the folder beside the code still counts.
    (repo.parent / "elsewhere").rename(repo / ".backlog")
    (repo.parent / "bin/qbs").unlink()
    (repo.parent / "bin/git").symlink_to(shutil.which("git"))
    ENV["PATH"] = str(repo.parent / "bin")
    assert run(repo, "tracked") == (0, "")
    # And only that kind: one that is not beside the code may be elsewhere, so it is not made.
    closing = repo.parent / "closing.md"
    closing.write_text("=== create research/chat/a.md\n# A\n")
    code, out = run(repo, "apply", closing, "001")
    assert code == 1 and "no research notes beside the code" in out and not (repo / ".research").exists(), out


def test_remove(repo, items, outside):
    def tree(name):
        path = repo / ".claude/worktrees" / name
        git(repo, "worktree", "add", "-qb", f"feat/{name}", path)
        (path / "work").write_text(name)
        git(path, "add", ".")
        git(path, "commit", "-qm", name)
        return path, git(path, "rev-parse", "HEAD")

    def stays(path, sha, why):
        code, out = run(repo, "remove", path, sha)
        assert code == 1 and why in out and path.exists(), out

    path, sha = tree("done")
    git(repo, "branch", "claude/done")  # where its session started
    git(repo, "branch", "claude/other")
    (path / "node_modules/x").mkdir(parents=True)
    (path / "node_modules/x/y.js").write_text("built")
    (repo / ".env").write_text("same")
    (path / ".env").write_text("same")
    stays(path, git(repo, "rev-parse", "HEAD"), "is not the merged")
    (path / "work").write_text("more")
    stays(path, sha, "uncommitted")
    git(path, "update-index", "--assume-unchanged", "work")
    stays(path, sha, "told not to look")
    git(path, "update-index", "--no-assume-unchanged", "work")
    git(path, "checkout", "-q", "work")
    (path / "new").touch()
    git(repo, "config", "status.showUntrackedFiles", "no")
    stays(path, sha, "uncommitted or untracked")
    (path / "new").unlink()
    (path / ".env").write_text("mine")
    stays(path, sha, "its .env differs")
    (path / ".env").write_text("same")
    (path / ".backlog").mkdir()
    (path / ".backlog/note.md").write_text("mine")
    stays(path, sha, "lacks its .backlog/note.md")
    if Path("/proc/self/cwd").exists():
        server = subprocess.Popen(["sleep", "60"], cwd=path)
        stays(path, sha, f"process {server.pid} works in it")
        server.kill()
        server.wait()
    odd = path / ".backlog/a $(touch pwned).md"
    odd.touch()
    stays(path, sha, "lacks its '.backlog/a $(touch pwned).md'")  # ready for a command line
    odd.unlink()
    code, out = run(repo, "remove", path, sha, ".backlog/note.md")
    assert code == 0 and not path.exists(), out
    assert git(repo, "branch", "--format=%(refname:short)") == "claude/other\nnext", out

    path, sha = tree("detached")
    git(path, "checkout", "-q", "--detach")
    stays(path, sha, "no branch")
    path, sha = tree("locked")
    git(repo, "worktree", "lock", path)
    stays(path, sha, "locked")
    assert git(repo, "branch", "--list", "feat/locked")
    stays(repo, git(repo, "rev-parse", "HEAD"), "not a linked worktree")
    stays(outside, sha, "not a linked worktree")


for name, test in list(globals().items()):
    if name.startswith("test_"):
        with tempfile.TemporaryDirectory() as repo_dir, tempfile.TemporaryDirectory() as outside:
            args = [*make(repo_dir), Path(outside).resolve()]
            test(*args[:test.__code__.co_argcount])
print("dispatch.py: ok")
