"""Bookkeeping for backlog-dispatch. Run it from the project's primary checkout.

  dispatch.py apply <closing file> <NNN>...
      Write an item session's closing edits (format: ../BRIEF.md). NNN are the items
      that session worked. Writes all of them or, when one does not fit, none. The
      closing file goes once everything in it is written.

  dispatch.py row <list> <NNN>... session|model|outcome <text>
      Fill that empty cell in each item's row of .backlog/dispatch/<list>.md.

  dispatch.py remove <worktree> <head SHA of its merged pull request> [<file to lose>...]
      Remove the worktree, its local branch and the one its session started on, unless
      that would lose something.

Exit 1 means nothing was changed, and the lines printed say why.
"""
import filecmp
import os
import re
import subprocess
import sys
from pathlib import Path

SHARED = (".backlog", ".specs", ".research", ".artifacts")
BOARD = "Decided by the board for the user"  # what marks a decision that counts as the user's
STATUSES = ("open", "doing", "done", "dropped")
KINDS = ("status", "append", "replace", "with", "create", "log")
# What qbs clean takes for build output, and Python's.
BUILD = {"target", "bin", "obj", "node_modules", "build", "dist", ".gradle", "__pycache__"}


class Refused(Exception):
    """Why something was not done, one reason per argument."""


def git(*args, at="."):
    done = subprocess.run(["git", "-C", str(at), *args], capture_output=True, text=True, errors="surrogateescape")
    if done.returncode:
        raise Refused(f"git {args[0]}: {done.stderr.strip()}")
    return done.stdout


def primary():
    return Path(git("rev-parse", "--path-format=absolute", "--git-common-dir").rstrip("\n")).parent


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


def place(root, name):
    """The file a closing edit names, if edits may go there."""
    parts = name.split("/")
    if parts[0] not in SHARED or len(parts) < 2:
        raise Refused(f"{name}: not below {', '.join(SHARED)}")
    # No "..", no hidden file such as a .git, and no name Windows reads as another one.
    if not all(re.fullmatch(r"\w([\w .,+@()-]*[\w)])?", part) for part in parts[1:]):
        raise Refused(f"{name}: not a plain path")
    if parts[0] == ".backlog" and parts[1].casefold() in ("dispatch", "dispatch.md"):
        raise Refused(f"{name}: a list holds the user's rules, so only the top session writes it")
    if parts[0] == ".backlog" and parts[1].casefold() == "items" != parts[1]:
        raise Refused(f"{name}: the folder is .backlog/items")  # the same one, on a Windows drive
    return unlinked(root, parts)


def unlinked(root, parts):
    # The shared folder may itself be a link, as to a notes vault. Nothing below it may.
    folder = (root / parts[0]).resolve()
    path = folder.joinpath(*parts[1:])
    if path.parent.resolve() != path.parent or path.is_symlink():
        raise Refused(f"{'/'.join(parts)}: goes through a link")
    if path.exists() and not path.is_file():
        raise Refused(f"{'/'.join(parts)}: not a file")
    return path


def item(root, number):
    found = sorted((root / ".backlog/items").glob(f"{number}-*.md")) if re.fullmatch(r"\d{3,}", number) else []
    if len(found) != 1:
        raise Refused(f"item {number}: {len(found)} files have that number")
    return unlinked(root, [".backlog", "items", found[0].name])


def head(text):
    """An item's frontmatter, or ""."""
    found = re.match(r"---\n.*?\n---(\n|$)", text, re.S)
    return found.group() if found else ""


def field(text, name):
    found = re.search(rf"^{name}:[ \t]*(.*?)[ \t]*$", head(text), re.M)
    return found.group(1) if found else ""


def times(lines, text):
    """How often these whole lines stand in the text."""
    return ("\n" + text + "\n").count("\n" + lines + "\n") if lines else 0


def plan(root, edits, own, numbers):
    """What applying the edits would write, {path: text}, with a line to print for each edit."""
    before, after, said, wrong = {}, {}, [], []

    def read(path):
        if path not in after:
            if not path.exists():
                raise Refused(f"{path}: no such file")
            before[path] = after[path] = path.read_bytes().decode().replace("\r\n", "\n")
        return after[path]

    for kind, name, *bodies in edits:
        bodies = [re.sub(r"<log:([\w-]+)>", lambda m: numbers.get(m.group(1), m.group()), b) for b in bodies]
        body = bodies[0]
        try:
            if kind == "log":
                if not field(body, "title") or field(body, "status") not in ("open", "triage"):
                    raise Refused("a new item needs frontmatter with a title and `status: open`")
                slug = re.sub(r"[^a-z0-9]+", "-", field(body, "title").lower())[:50].strip("-") or "item"
                path = unlinked(root, [".backlog", "items", f"{numbers[name]}-{slug}.md"])
                if path.exists():
                    said.append(f"{path.name}: already there")
                else:
                    after[path] = body + "\n"
                    said.append(f"{path.name}: logged")
                continue
            if kind == "create":
                path = place(root, name)
                if path.parent == (root / ".backlog").resolve() / "items":
                    raise Refused("a new item is a `log` edit, which gives it its number")
                if path in after or path.exists() and read(path) != body + "\n":
                    raise Refused("is there already, with other text")
                said.append(f"{name}: already there" if path.exists() else f"{name}: created")
                after[path] = body + "\n"
                continue

            number, _, status = name.partition(" ")
            path = item(root, number) if number.isdigit() else place(root, name)
            text = read(path)
            if kind == "status":
                if number not in own:
                    raise Refused("not an item this session worked")
                if status not in STATUSES or body.strip():
                    raise Refused(f"takes one of {', '.join(STATUSES)}, and no text")
                old = field(text, "status")
                if not old:
                    raise Refused("has no status")
                top = head(text)
                after[path] = re.sub(r"^status:.*$", f"status: {status}", top, count=1, flags=re.M) + text[len(top):]
                said.append(f"{path.name}: status {old} -> {status}")
            elif not body or kind == "replace" and len(bodies) != 2:
                raise Refused("has no text" if kind == "append" else "needs the old lines, then `=== with` and the new ones")
            elif kind == "append":
                if times(body, text):
                    said.append(f"{path.name}: text already there")
                else:
                    after[path] = text.rstrip("\n") + "\n\n" + body + "\n"
                    said.append(f"{path.name}: {body.count(chr(10)) + 1} lines added")
            else:
                new = bodies[1]
                if times(new, text) and (times(body, new) or not times(body, text)):
                    said.append(f"{path.name}: text already replaced")
                elif times(body, text) != 1:
                    raise Refused(f"the lines to replace are there {times(body, text)} times, not once")
                else:
                    old, new = "\n" + body + "\n", "\n" + new + "\n" if new else "\n"
                    after[path] = ("\n" + text + "\n").replace(old, new)[1:-1]
                    said.append(f"{path.name}: {body.count(chr(10)) + 1} lines replaced")
        except Refused as why:
            wrong.append(f"{kind} {name}: {why}")
    for path, text in before.items():
        if path.parent.name == "items" and path.name.split("-")[0] not in own and head(after[path]) != head(text):
            wrong.append(f"{path.name}: its frontmatter would change, and this session did not work it")
    for path, text in after.items():
        if path.parent.name != "items" and BOARD in before.get(path, "") + text and before.get(path) != text:
            wrong.append(f"{path.name}: a board's decision, which only its meeting or the top session writes")
    if wrong:
        raise Refused(*wrong)
    return {path: text for path, text in after.items() if before.get(path) != text}, said


def claim(items, taken):
    """The next free number, claimed as `qbs backlog new` does, so no two items share one."""
    n = max([int(p.name.split("-")[0]) for p in items.glob("[0-9]*-*.md")], default=0)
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
    if not own:
        raise Refused("name the items this session worked")
    root = primary()
    edits = parse(Path(source).read_text(encoding="utf-8"))
    items = unlinked(root, [".backlog", "items", "x"]).parent
    labels = [name for kind, name, *_ in edits if kind == "log"]
    if len(set(labels)) != len(labels) or not all(re.fullmatch(r"[\w-]+", name) for name in labels):
        raise Refused("each `log` needs a one-word name of its own")
    # An item an interrupted run already logged keeps its number.
    logged = {p.read_text(encoding="utf-8", errors="replace"): p.name.split("-")[0]
              for p in items.glob("[0-9]*-*.md") if p.is_file()} if labels else {}
    numbers = {name: logged.get(body[0] + "\n") for kind, name, *body in edits if kind == "log"}
    plan(root, edits, own, {name: n or "000" for name, n in numbers.items()})
    claims = []
    try:
        for name in labels:
            numbers[name] = numbers[name] or claim(items, claims)
        files, said = plan(root, edits, own, numbers)
        for path, text in files.items():
            path.parent.mkdir(parents=True, exist_ok=True)
            if path.exists():
                crlf = b"\r\n" in path.read_bytes()
                path.write_bytes((text.replace("\n", "\r\n") if crlf else text).encode())
            else:
                with path.open("x", encoding="utf-8", newline="") as new:
                    new.write(text)
    finally:
        for file in claims:
            file.unlink()
    print(*said, sep="\n")
    Path(source).unlink()


# --- row -------------------------------------------------------------------


def row(name, *args):
    column = next((i for i, a in enumerate(args) if a in ("session", "model", "outcome")), 0)
    if not column or len(args) != column + 2 or not re.fullmatch(r"\w[\w.-]*", name):
        raise Refused(__doc__)
    numbers, what, text = args[:column], args[column], " ".join(args[-1].split()).replace("|", r"\|")
    path = unlinked(primary(), [".backlog", "dispatch", name + ".md"])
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
        if cell[at].strip() not in ("", text):
            raise Refused(f"item {number}: its {what} is already {cell[at].strip()!r}")
        cell[at] = f" {text} "
        lines[rows[0]] = "|".join(cell)
    path.write_bytes("\n".join(lines).encode())
    print(f"{name}: {what} of {', '.join(numbers)} filled in")


# --- remove ----------------------------------------------------------------


def unsaved(tree, root):
    """The ignored files outside build output that the primary checkout has no equal of."""
    tracked = {str(d) for f in git("ls-files", "-z", at=tree).split("\0") for d in Path(f).parents}
    built = {}

    def output(folder):
        if folder not in built:
            built[folder] = str(folder) not in tracked and (
                folder.name in BUILD or (tree / folder / "CACHEDIR.TAG").is_file())
        return built[folder]

    for name in git("ls-files", "-zoi", "--exclude-standard", at=tree).split("\0"):
        file, copy = tree / name, (root / name).resolve()
        if not name or any(output(d) for d in Path(name).parents) or file.is_symlink():
            continue
        # A name that is a folder is another repository, which Git does not look into.
        if not (file.is_file() and copy.is_file() and tree not in copy.parents and filecmp.cmp(file, copy, False)):
            yield name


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
    if git("status", "--porcelain", "--untracked-files=normal", "--ignore-submodules=none", at=tree):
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
    wrong += [f"the primary checkout has no equal of its {name}" for name in unsaved(tree, root) if name not in lose]
    if wrong:
        raise Refused(*(f"{tree} stays: {why}" for why in wrong))
    git("worktree", "remove", str(tree))
    print(f"removed {tree}")
    # The app names the branch a session starts on after its worktree. One with commits of its own stays.
    started = [b for b in git("for-each-ref", "--format=%(refname:short)", "--merged", sha, "refs/heads").split()
               if b.rpartition("/")[2] == tree.name and b != branch]
    for old in [branch, *started]:
        print(git("branch", "-D", old).strip())


if __name__ == "__main__":
    commands = {"apply": apply, "row": row, "remove": remove}
    if len(sys.argv) < 4 or sys.argv[1] not in commands:
        sys.exit(__doc__)
    try:
        commands[sys.argv[1]](*sys.argv[2:])
    except (Refused, OSError, UnicodeError) as why:
        sys.exit("\n".join(map(str, why.args if isinstance(why, Refused) else [why])))
