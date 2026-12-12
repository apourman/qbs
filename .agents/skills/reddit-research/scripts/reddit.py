#!/usr/bin/env python3
"""Search subreddits, list the threads, and save the ones you pick as Markdown.

  python3 reddit.py search "trading bot strategy" -s ai_trading -s algotrading --time year
  python3 reddit.py download 1 3 5 --top 20 --out .research/<topic>/sources

Everything comes from the Arctic Shift Reddit archive, so no Reddit login is needed.
"""
import argparse, json, re, sys, time
from functools import partial
from datetime import datetime, timedelta, timezone
from pathlib import Path
from urllib.parse import urlencode
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen

BASE = "https://www.reddit.com"
ARCTIC = "https://arctic-shift.photon-reddit.com/api/"
DAYS = {"day": 1, "week": 7, "month": 30, "year": 365, "all": None}
HOME = Path.home() / ".local/share/reddit-saver"
LAST = HOME / "last-search.json"
DELAY = 1.0  # pause between threads; the archive is free and volunteer-run


def when(ts):
    return datetime.fromtimestamp(ts, timezone.utc).strftime("%Y-%m-%d")


# --- Reddit data -------------------------------------------------------------

def arctic(path, **params):
    """Query the Arctic Shift Reddit archive (Reddit blocks automated search of its own).
    The archive is volunteer-run and often busy, so wait and retry a few times."""
    url = ARCTIC + path + "?" + urlencode({k: v for k, v in params.items() if v is not None})
    for wait in (10, 30, None):
        try:
            with urlopen(Request(url, headers={"User-Agent": "reddit-saver"}), timeout=90) as r:
                body = json.load(r)
        except HTTPError as e:
            try:
                body = json.loads(e.read())
            except ValueError:
                body = {}
            body.setdefault("error", f"HTTP {e.code}")
        except (URLError, TimeoutError) as e:
            body = {"error": f"Timeout ({e})"}
        if not body.get("error"):
            return body["data"]
        if "timeout" not in body["error"].lower() or wait is None:
            raise RuntimeError(body["error"])
        print(f"  archive busy, retrying in {wait}s...", file=sys.stderr)
        time.sleep(wait)


FIELDS = "id,title,subreddit,score,num_comments,created_utc"
SCAN_PAGES = 50  # safety cap: 5,000-50,000 posts, depending on how much the archive sends per page


def scan(fetch, sub, query, after):
    """Keyword search times out on busy subreddits, so read posts newest first back to `after`
    and match locally. If the archive gives up partway, keep what was found and say so."""
    words, found, before = query.lower().split(), [], None
    for _ in range(SCAN_PAGES):
        try:
            batch = fetch(subreddit=sub, after=after, before=before, limit="auto", fields=FIELDS + ",selftext")
        except RuntimeError as e:
            reach = f"results only reach back to {when(before)}" if before else "no results from it"
            print(f"  r/{sub}: archive gave up ({e}); {reach}", file=sys.stderr)
            break
        found += [p for p in batch if all(w in (p["title"] + " " + (p.get("selftext") or "")).lower() for w in words)]
        if len(batch) < 100:
            break
        before = batch[-1]["created_utc"]
    else:
        print(f"  r/{sub}: stopped after {SCAN_PAGES} pages; results only reach back to {when(before)}", file=sys.stderr)
    for p in found:
        p.pop("selftext", None)
    return found


def search(fetch, query, subs, sort, t, limit):
    after = (datetime.now(timezone.utc) - timedelta(days=DAYS[t])).strftime("%Y-%m-%d") if DAYS[t] else None
    results = []
    for s in subs:  # the archive searches one subreddit per request
        try:
            # ponytail: newest 100 matches per subreddit; page with `before` if that proves too few
            results += fetch(subreddit=s, query=query, after=after, limit=100, fields=FIELDS)
        except RuntimeError as e:
            if "timeout" not in str(e).lower():
                print(f"  r/{s}: skipped ({e})", file=sys.stderr)
                continue
            print(f"  r/{s} is too busy for archive search, scanning its recent posts instead...", file=sys.stderr)
            results += scan(fetch, s, query, after)
    key = {"new": "created_utc", "top": "score", "comments": "num_comments"}[sort]
    return sorted(results, key=lambda p: p[key] or 0, reverse=True)[:limit]


def best_first(children, top=None):
    """Highest-scored comments first at every level; keep only the `top` best top-level ones."""
    kept = sorted((c for c in children if c["kind"] == "t1"), key=lambda c: c["data"].get("score") or 0, reverse=True)
    for c in kept:
        if c["data"].get("replies"):
            c["data"]["replies"]["data"]["children"] = best_first(c["data"]["replies"]["data"]["children"])
    return kept[:top]


def fetch_thread(get, tid, top=None):
    posts = get("posts/ids", ids=tid)
    if not posts:
        raise RuntimeError("not in the archive (mistyped, or posted in the last few minutes)")
    p = posts[0]
    # ponytail: threads past 25,000 comments lose the rest; page with parent_id if one ever matters
    comments = best_first(get("comments/tree", link_id=tid, limit=25000), top)
    return {"url": BASE + p["permalink"], "post": p, "top": top,
            "saved_at": datetime.now(timezone.utc).isoformat(), "comments": comments}


# --- Markdown ----------------------------------------------------------------

def comment_lines(children, depth=0):
    for c in children:
        if c["kind"] != "t1":
            continue
        d, pad = c["data"], "  " * depth
        yield f"{pad}- **u/{d.get('author')}** · {d.get('score')} pts · {when(d['created_utc'])}"
        for line in (d.get("body") or "").strip().splitlines() or [""]:
            yield f"{pad}  {line}" if line.strip() else ""
        if d.get("replies"):
            yield from comment_lines(d["replies"]["data"]["children"], depth + 1)


def to_markdown(thread):
    p = thread["post"]
    lines = [f"# {p['title']}", "",
             f"r/{p['subreddit']} · u/{p.get('author')} · {when(p['created_utc'])} · "
             f"{p.get('score')} pts · {p.get('num_comments')} comments",
             f"{thread['url']}  (saved {thread['saved_at'][:10]})", ""]
    if p.get("selftext"):
        lines += [p["selftext"].strip(), ""]
    elif p.get("url") and "/comments/" not in p["url"]:
        lines += [f"Link: {p['url']}", ""]
    top = thread.get("top")
    heading = f"## Top {top} comments, highest score first" if top else "## Comments, highest score first"
    lines += [heading, "", *comment_lines(thread["comments"])]
    return "\n".join(lines) + "\n"


# --- Commands ----------------------------------------------------------------

def cmd_search(a):
    subs = [s.strip().removeprefix("r/") for s in ",".join(a.sub).split(",") if s.strip()]
    results = search(partial(arctic, "posts/search"), a.query, subs, a.sort, a.time, a.limit)
    HOME.mkdir(parents=True, exist_ok=True)
    LAST.write_text(json.dumps({"query": a.query, "subs": subs, "results": results}))
    if not results:
        return print("No threads found.")
    print(f"{'#':>3}  {'subreddit':<16} {'score':>6} {'cmts':>5}  {'date':<10}  title")
    for i, p in enumerate(results, 1):
        print(f"{i:>3}  {p['subreddit']:<16} {p['score'] or 0:>6} {p['num_comments'] or 0:>5}  {when(p['created_utc'])}  {p['title']}")
    print(f"\nSave threads with: python3 {sys.argv[0]} download 1 3 5 --top 20 --out DIR   (or: download all)")


def pick(targets):
    last = json.loads(LAST.read_text())["results"] if LAST.exists() else []
    ids = []
    for t in targets:
        if t == "all":
            ids += [p["id"] for p in last]
        elif t.isdigit():
            if not 1 <= int(t) <= len(last):
                sys.exit(f"No result #{t} in the last search ({len(last)} results).")
            ids.append(last[int(t) - 1]["id"])
        else:  # a thread URL or ID
            m = re.search(r"/comments/([a-z0-9]+)", t, re.I)
            ids.append(m.group(1) if m else t)
    return ids


def cmd_download(a):
    ids = pick(a.targets)
    a.out.mkdir(parents=True, exist_ok=True)
    for i, tid in enumerate(ids, 1):
        if i > 1:
            time.sleep(DELAY)
        print(f"[{i}/{len(ids)}] {tid} ... ", end="", flush=True)
        try:
            thread = fetch_thread(arctic, tid, a.top)
        except RuntimeError as e:
            print(f"skipped: {e}")
            continue
        p = thread["post"]
        slug = re.sub(r"[^a-z0-9]+", "-", p["title"].lower()).strip("-")[:60]
        dest = a.out / f"{p['subreddit'].lower()}-{tid}-{slug}.md"
        dest.write_text(to_markdown(thread), encoding="utf-8")
        print(dest)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    s = sub.add_parser("search", help="search subreddits and list threads")
    s.add_argument("query")
    s.add_argument("-s", "--sub", action="append", required=True, help="subreddit (repeat, or comma separated)")
    s.add_argument("--sort", default="comments", choices=["comments", "top", "new"])
    s.add_argument("--time", default="all", choices=list(DAYS))
    s.add_argument("--limit", type=int, default=50, help="max threads to list (default 50)")
    s.set_defaults(fn=cmd_search)

    d = sub.add_parser("download", help="save threads from the last search as Markdown")
    d.add_argument("targets", nargs="+", help="result numbers, 'all', thread URLs or IDs")
    d.add_argument("--top", type=int, help="keep only the N highest-scored top-level comments and their replies")
    d.add_argument("--out", type=Path, required=True, help="folder for the Markdown files")
    d.set_defaults(fn=cmd_download)

    a = ap.parse_args()
    if a.cmd == "download" and a.top is not None and a.top < 1:
        ap.error("--top must be 1 or more")
    a.fn(a)


if __name__ == "__main__":
    main()
