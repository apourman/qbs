"""Bookkeeping for backlog-dispatch. Run it from the project's primary checkout.

  dispatch.py apply <closing file> <NNN>...
      Write an item session's closing edits (format: ../BRIEF.md). NNN are the items
      that session worked. Writes all of them or, when one does not fit, none. The
      closing file goes once everything in it is written. One that Git tracks may have
      come with the project, so it is refused.

  dispatch.py tracked
      Name each dispatch list and shared brief that Git tracks in this project, one a line.

  dispatch.py row <list> <NNN>... session|model|outcome <text>
      Fill that cell in each item's row of dispatch/<list>.md in the backlog. Only a model
      may replace what the cell holds. A session is its id alone. With - for the text,
      it is read from standard input.

  dispatch.py remove <worktree> <head SHA of its merged pull request> [<file to lose>...]
      Remove the worktree, its local branch and the one its session started on, unless
      that would lose something.

It asks `qbs notes` where the project's notes are. A failure changes nothing, and the lines printed say why.
"""
import codecs
import filecmp
import os
import re
import shlex
import shutil
import subprocess
import sys
from pathlib import Path

NOTES = ("backlog", "specs", "research", "artifacts")
BOARD = "Decided by the board for the user"  # what marks a decision that counts as the user's
STATUSES = ("open", "doing", "done", "dropped")
KINDS = ("status", "append", "replace", "with", "create", "log")
# What qbs clean takes for build output, and Python's.
BUILD = {"target", "bin", "obj", "node_modules", "build", "dist", ".gradle", "__pycache__"}


class Refused(Exception):
    """Why something was not done, one reason per argument."""


def git(*args, at="."):
    done = subprocess.run(["git", "-C", str(at), *args], capture_output=True, encoding="utf-8",
                          errors="surrogateescape")
    if done.returncode:
        raise Refused(f"git {args[0]}: {done.stderr.strip()}")
    return done.stdout


def tracks(file):
    """Whether Git tracks this file or link, in any letter case, since a Windows drive takes each for the same.

    Git runs at the top of the repository only: a folder below it can pass for one, with settings that name commands.
    """
    file = file.parent.resolve() / file.name
    top = next((folder for folder in file.parents if (folder / ".git").exists()), None)
    return bool(top and git("ls-files", "--", f":(literal,icase){file.relative_to(top).as_posix()}", at=top))


def primary():
    return Path(git("rev-parse", "--path-format=absolute", "--git-common-dir").rstrip("\n")).parent


def notes(root, kind):
    """The folder of the project's notes of this kind, as `qbs notes` prints it."""
    try:
        done = subprocess.run(["qbs", "notes", kind], cwd=root, capture_output=True, encoding="utf-8",
                              errors="surrogateescape")
    except FileNotFoundError:
        done = None
    if done and not done.returncode:
        return Path(done.stdout.rstrip("\r\n"))
    if done and 'unknown command "notes"' not in done.stderr:
        raise Refused(f"qbs notes {kind}: {done.stderr.strip()}")
    # A qbs from before `qbs notes` knows notes beside the code only.
    if not any((root / f".{name}").is_dir() for name in NOTES):
        raise Refused("no notes beside the code, and qbs is missing or too old to say where they are: `qbs update` updates it")
    return root / f".{kind}"


# --- apply -----------------------------------------------------------------


def parse(text):
    """The edits of a closing file, as [kind, what it names, body]."""
    edits = []
    for n, line in enumerate(text.replace("\r\n", "\n").split("\n"), 1):
        if line.startswith("=== "):
            kind, _, name = line[4:].strip().partition(" ")
            if kind not in KINDS:
                raise Refused(f"line {n}: no edit is called {kind!r}")
            if kind == "with":
                if not edits or edits[-1][0] != "replace" or len(edits[-1]) == 4:
                    raise Refused(f"line {n}: `with` belongs right after a `replace`")
                edits[-1].append([])
            else:
                edits.append([kind, name.strip(), []])
        elif edits:
            edits[-1][-1].append(line)
        elif line.strip():
            raise Refused(f"line {n}: text before the first `=== ` line")
    if not edits:
        raise Refused("no edits in it")
    return [e[:2] + ["\n".join(body).strip("\n") for body in e[2:]] for e in edits]


def lists(root):
    """Each dispatch list and shared brief there is. The user's rules are in them."""
    backlog = notes(root, "backlog")
    folder = backlog / "dispatch"
    return [backlog / "dispatch.md", *sorted(folder.glob("*.md")), *sorted(folder.glob("briefs/*.md"))]


def place(root, name):
    """The file a closing edit names, if edits may go there."""
    parts = name.split("/")
    parts[0] = parts[0].removeprefix(".")  # as an older brief has it
    if parts[0] not in NOTES or len(parts) < 2:
        raise Refused(f"{name}: not below {', '.join(NOTES)}")
    # No "..", no hidden file such as a .git, and no name Windows reads as another one.
    if not all(re.fullmatch(r"\w([\w .,+@()-]*[\w)])?", part) for part in parts[1:]):
        raise Refused(f"{name}: not a plain path")
    if parts[0] == "backlog" and parts[1].casefold() in ("dispatch", "dispatch.md"):
        raise Refused(f"{name}: a list holds the user's rules, so only the top session writes it")
    if parts[0] == "backlog" and parts[1].casefold() == "items" != parts[1]:
        raise Refused(f"{name}: the folder is backlog/items")  # the same one, on a Windows drive
    path = unlinked(root, parts)
    folder = notes(root, "backlog") / "dispatch"  # it, the briefs or a list may be a link, so that a list has another name too
    held = {str(p.resolve()).casefold() for p in (folder, folder / "briefs", *lists(root))}
    if any(str(p).casefold() in held for p in (path, *path.parents)):
        raise Refused(f"{name}: leads to the lists, which only the top session writes")
    return path


def unlinked(root, parts):
    # The shared folder may itself be a link the user made, as to a notes vault. Nothing below it may.
    folder = notes(root, parts[0])
    if folder.is_symlink() and tracks(folder):
        raise Refused(f"{'/'.join(parts)}: Git tracks the link {folder.name}, so it may have come with the project")
    folder = folder.resolve()
    path = folder.joinpath(*parts[1:])
    if path.parent.resolve() != path.parent or path.is_symlink():
        raise Refused(f"{'/'.join(parts)}: goes through a link")
    if path.exists() and not path.is_file():
        raise Refused(f"{'/'.join(parts)}: not a file")
    return path


def item(root, number):
    found = sorted((notes(root, "backlog") / "items").glob(f"{number}-*.md")) if re.fullmatch(r"\d{3,}", number) else []
    if len(found) != 1:
        raise Refused(f"item {number}: {len(found)} files have that number")
    return unlinked(root, ["backlog", "items", found[0].name])


def head(text):
    """An item's frontmatter, or ""."""
    found = re.match(r"---\n.*?\n---\n?", text, re.S)  # as qbs reads it
    return found.group() if found else ""


def field(text, name):
    found = re.search(rf"^{name}:[ \t]*(.*?)[ \t]*$", head(text), re.M)
    return found.group(1) if found else ""


def whole(lines):
    """A pattern for each place where these whole lines stand, overlapping ones too."""
    return re.compile(rf"^(?={re.escape(lines)}$)", re.M)


def plan(root, edits, own, numbers):
    """What the edits would write, {path: text}, with a line to print for each edit."""
    before, after, said, wrong = {}, {}, [], []
    items = notes(root, "backlog").resolve() / "items"

    def number_of(label):
        if label[1] not in numbers:
            raise Refused(f"no `log` edit is called {label[1]}")
        return numbers[label[1]]

    def read(path):
        if path not in after:
            if not path.exists():
                raise Refused("no such file")
            before[path] = after[path] = path.read_bytes().decode("utf-8-sig").replace("\r\n", "\n")
        return after[path]

    def create(path, text):
        if path in after or path.exists():
            raise Refused("is there already")
        after[path] = text + "\n"

    def edit(kind, name, body, new=None):
        if kind == "log":
            if not field(body, "title") or field(body, "status") not in ("open", "triage"):
                raise Refused("a new item needs frontmatter with a title and `status: open`")
            slug = re.sub(r"[^a-z0-9]+", "-", field(body, "title").lower())[:50].strip("-") or "item"
            path = unlinked(root, ["backlog", "items", f"{numbers[name]}-{slug}.md"])
            create(path, body)
            return f"{path.name}: logged"
        if kind == "create":
            path = place(root, name)
            if path.parent == items:
                raise Refused("a new item is a `log` edit, which gives it its number")
            create(path, body)
            return f"{name}: created"

        number, _, status = name.partition(" ")
        path = item(root, number) if number.isdigit() else place(root, name)
        text = read(path)
        if kind == "status":
            old, top = field(text, "status"), head(text)
            if number not in own:
                raise Refused("not an item this session worked")
            if status not in STATUSES or body:
                raise Refused(f"takes one of {', '.join(STATUSES)}, and no text")
            if old not in ("open", "doing", status):
                raise Refused(f"is {old or 'without a status'} by now")
            after[path] = re.sub(r"^status:.*$", f"status: {status}", top, count=1, flags=re.M) + text[len(top):]
            return f"{path.name}: status {old} -> {status}"
        if not body or kind == "replace" and new is None:
            raise Refused("has no text" if kind == "append" else "needs the old lines, then `=== with` and the new ones")
        lines = f"{path.name}: {len(body.splitlines())} lines"
        if kind == "append":
            after[path] = text.rstrip("\n") + "\n\n" + body + "\n"
            return f"{lines} added"
        found = [m.start() for m in whole(body).finditer(text)]
        if len(found) != 1:
            raise Refused(f"the lines to replace are there {len(found)} times, not once")
        rest = text[found[0] + len(body):]
        after[path] = text[:found[0]] + (new + rest if new else rest[1:])
        return f"{lines} replaced"

    for kind, name, *bodies in edits:
        try:
            said.append(edit(kind, name, *(re.sub(r"<log:([\w-]+)>", number_of, b) for b in bodies)))
        except Refused as why:
            wrong.append(f"{kind} {name}: {why}")
    for path, text in after.items():
        old = before.get(path, "")
        if path.parent == items and re.match(r"\d{3,}-.*\.md$", path.name):
            if path in before and path.name.split("-")[0] not in own and head(text) != head(old):
                wrong.append(f"{path.name}: its frontmatter would change, and this session did not work it")
        elif BOARD in old + text:
            wrong.append(f"{path.name}: a board's decision, which only its meeting or the top session writes")
        if any(folder in after for folder in path.parents):
            wrong.append(f"{path}: below another file of these edits")
    if wrong:
        raise Refused(*wrong)
    return after, said


def claim(items, taken):
    """The next free number, claimed as `qbs backlog new` does, so no two items share one."""
    n = max([int(m[1]) for m in (re.match(r"(\d+)-.*\.md$", p.name) for p in items.iterdir()) if m and int(m[1]) < 2**30],
            default=0)
    while True:
        n += 1
        file = items / f".{n:03}.claim"
        try:
            file.open("x").close()
        except FileExistsError:
            continue
        taken.append(file)
        if not list(items.glob(f"{n:03}-*.md")):
            return f"{n:03}"


def apply(source, *own):
    root = primary()
    if tracks(Path(source)) or tracks(Path(source).resolve()):
        raise Refused(f"{source}: Git tracks it, so it may have come with the project")
    edits = parse(Path(source).read_text(encoding="utf-8-sig"))
    labels = [name for kind, name, *_ in edits if kind == "log"]
    if len(set(labels)) != len(labels) or not all(re.fullmatch(r"[\w-]+", name) for name in labels):
        raise Refused("each `log` needs a one-word name of its own")
    plan(root, edits, own, dict.fromkeys(labels, "000"))
    items = unlinked(root, ["backlog", "items", "x"]).parent
    scratch, ready = [], []
    try:
        numbers = {name: claim(items, scratch) for name in labels}
        files, said = plan(root, edits, own, numbers)
        # Everything is on the disk before the first file changes, so a full one changes nothing.
        for path, text in files.items():
            path.parent.mkdir(parents=True, exist_ok=True)
            new = path.with_name(f".closing-{os.getpid()}-{len(ready)}")
            scratch.append(new)
            was = path.read_bytes() if path.exists() else b""  # its line ends and byte order mark stay
            text = text.replace("\n", "\r\n") if b"\r\n" in was else text
            new.write_bytes(text.encode("utf-8-sig" if was.startswith(codecs.BOM_UTF8) else "utf-8"))
            if path.exists():
                shutil.copymode(path, new)
            ready.append((new, path))
        for new, path in ready:
            new.replace(path)
    finally:
        for file in scratch:
            file.unlink(missing_ok=True)
    print(*said, sep="\n")
    Path(source).unlink()


# --- tracked ---------------------------------------------------------------


def tracked(root):
    """The dispatch files that came with the project: Git tracks them, or a submodule they are in."""
    root = root.resolve()
    names = set(git("ls-files", "-z", at=root).casefold().split("\0"))
    found = []
    for path in lists(root):
        real = path.resolve()  # the project may link its backlog to a folder it tracks, or track the link
        if any(root in p.parents and str(p.relative_to(root)).casefold() in names
               for p in (path, *path.parents, real, *real.parents)):
            found.append(path.relative_to(root) if root in path.parents else path)
    return found


# --- row -------------------------------------------------------------------


def row(name, *args):
    *numbers, what, text = args
    if not numbers or what not in ("session", "model", "outcome") or not re.fullmatch(r"\w[\w.-]*", name):
        raise Refused(__doc__)
    if text == "-":
        text = sys.stdin.buffer.read().decode()
    text = " ".join(text.split()).replace("|", r"\|")
    if not text:
        raise Refused("no text to fill in")
    if what == "session" and not re.fullmatch(r"[\w-]+", text):
        raise Refused("the session cell takes the session's id alone")
    path = unlinked(primary(), ["backlog", "dispatch", name + ".md"])
    lines = path.read_bytes().decode().split("\n")
    cells = [re.split(r"(?<!\\)\|", line) if line.startswith("|") else [] for line in lines]
    top = next((c for c in cells if c and c[1].strip() == "item"), [])
    at = next((i for i, c in enumerate(top) if c.strip() == what), 0)
    if not at:
        raise Refused(f"{name}: its table has no {what} column")
    for number in numbers:
        rows = [i for i, c in enumerate(cells) if len(c) == len(top) and re.match(rf"{re.escape(number)}\b", c[1].strip())]
        if len(rows) != 1:
            raise Refused(f"item {number}: {len(rows)} rows in {name}")
        cell = cells[rows[0]]
        if what != "model" and cell[at].strip() not in ("", text):
            raise Refused(f"item {number}: its {what} is already {cell[at].strip()!r}")
        cell[at] = f" {text} "
        lines[rows[0]] = "|".join(cell)
    path.write_bytes("\n".join(lines).encode())
    print(f"{name}: {what} of {', '.join(numbers)} filled in")


# --- remove ----------------------------------------------------------------


def unsaved(tree, root):
    """The ignored files outside build output that the primary checkout, or for a note the folder
    of its kind, lacks or has otherwise, as (name, whether it has one)."""
    tracked = {str(d) for f in git("ls-files", "-z", at=tree).split("\0") for d in Path(f).parents}
    built, kinds = {}, {}

    def kept(name):
        kind, _, rest = name.partition("/")
        if kind[:1] != "." or kind[1:] not in NOTES or not rest:
            return root / name
        if kind not in kinds:
            kinds[kind] = notes(root, kind[1:])
        return kinds[kind] / rest

    def output(folder):
        if folder not in built:
            built[folder] = str(folder) not in tracked and (
                folder.name in BUILD or (tree / folder / "CACHEDIR.TAG").is_file())
        return built[folder]

    for name in git("ls-files", "-zoi", "--exclude-standard", at=tree).split("\0"):
        file, copy = tree / name, kept(name).resolve()
        if not name or any(output(d) for d in Path(name).parents) or file.is_symlink():
            continue
        # A name that is a folder is another repository, which Git does not look into.
        if not (file.is_file() and copy.is_file() and tree not in copy.parents and filecmp.cmp(file, copy, False)):
            yield name, copy.exists()


def remove(worktree, sha, *lose):
    root, tree = primary().resolve(), Path(worktree).resolve()
    listed = [dict(line.partition(" ")[::2] for line in block.split("\n"))
              for block in git("worktree", "list", "--porcelain").strip().split("\n\n")]
    entry = next((t for t in listed[1:] if Path(t["worktree"]).resolve() == tree), None)
    if entry is None or tree == root:
        raise Refused(f"{worktree}: not a linked worktree of this repository")
    branch = entry.get("branch", "").replace("refs/heads/", "", 1)
    wrong = []
    if not branch:
        wrong.append("it has no branch checked out")
    if entry["HEAD"] != sha:
        wrong.append(f"its head {entry['HEAD']} is not the merged {sha}")
    if git("status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none", at=tree):
        wrong.append("it has uncommitted or untracked files")
    if any(line[0].islower() or line[0] == "S" for line in git("ls-files", "-v", at=tree).splitlines()):
        wrong.append("Git was told not to look at some of its files")
    for cwd in Path("/proc").glob("[0-9]*/cwd"):
        try:
            at = Path(os.readlink(cwd))
        except OSError:  # ended, or another user's
            continue
        if at == tree or tree in at.parents:
            wrong.append(f"process {cwd.parent.name} works in it")
    for name, there in unsaved(tree, root):
        if there:
            wrong.append(f"its {name} differs from the primary checkout's, so keep both")
        elif name not in lose:
            wrong.append(f"the primary checkout lacks its {shlex.quote(name)}")
    if wrong:
        raise Refused(*(f"{tree} stays: {why}" for why in wrong))
    # The app names the branch a session starts on after its worktree. One with commits of its own stays.
    merged = git("for-each-ref", "--format=%(refname:short) %(worktreepath)", "--merged", sha, "refs/heads").splitlines()
    started = [b for b, _, at in (line.partition(" ") for line in merged)
               if b.rpartition("/")[2] == tree.name and b != branch and not at]
    git("worktree", "remove", str(tree))
    print(f"removed {tree}")
    for old in [branch, *started]:
        print(git("branch", "-D", old).strip())


if __name__ == "__main__":
    commands = {"apply": apply, "row": row, "remove": remove,  # names as bytes, since one may not be UTF-8
                "tracked": lambda: sys.stdout.buffer.writelines(os.fsencode(f"{p}\n") for p in tracked(primary()))}
    if sys.argv[1:] != ["tracked"] and (len(sys.argv) < 4 or sys.argv[1] not in ("apply", "row", "remove")):
        sys.exit(__doc__)
    try:
        commands[sys.argv[1]](*sys.argv[2:])
    except (Refused, OSError, UnicodeError, RuntimeError) as why:  # the last for a link that leads to itself
        sys.exit("\n".join(map(str, why.args if isinstance(why, Refused) else [why])))
