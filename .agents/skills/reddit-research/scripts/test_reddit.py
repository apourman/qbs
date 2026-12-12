"""Self-check against fake archive data: python3 test_reddit.py"""
import sys
sys.dont_write_bytecode = True  # keep __pycache__ out of the skill folder, which ships embedded
import reddit


def t1(id, body, score, replies=""):
    return {"kind": "t1", "data": {"id": id, "author": "u_" + id, "score": score, "created_utc": 1767225600, "body": body, "replies": replies}}


def listing(children):
    return {"kind": "Listing", "data": {"children": children}}


POST = {"id": "abc", "title": "Post abc", "subreddit": "ai_trading", "author": "op", "created_utc": 1767225600,
        "score": 5, "num_comments": 5, "selftext": "hello", "permalink": "/r/ai_trading/comments/abc/x/"}
TREE = [t1("c1", "first", 2, listing([t1("c3", "low reply", 1), t1("c5", "high reply", 8)])),
        t1("c2", "second", 10, listing([t1("c4", "deep reply\nline two", 3)]))]


def archive_get(path, **params):
    if path == "posts/ids":
        return [POST] if params["ids"] == "abc" else []
    assert path == "comments/tree" and params["link_id"] == "abc"
    return TREE


def fake_archive(subreddit, **params):
    assert params["after"] is None
    if subreddit == "ai_trading":
        assert params["query"] == "edge"
        return [{"id": "p1", "score": 9, "num_comments": 1, "created_utc": 3}, {"id": "p2", "score": 1, "num_comments": 50, "created_utc": 1}]
    if subreddit == "private":
        raise RuntimeError("HTTP 403")
    if "query" in params or params["before"]:  # busy subreddit: keyword search and the second scan page time out
        raise RuntimeError("Timeout. Maybe slow down a bit")
    filler = [{"id": f"f{i}", "title": "unrelated", "selftext": None, "score": 99, "num_comments": 99, "created_utc": 99 - i} for i in range(99)]
    return [{"id": "p3", "title": "My EDGE", "selftext": "", "score": 5, "num_comments": 7, "created_utc": 100}] + filler


# One subreddit erroring and another giving up mid-scan still keep everything already found.
subs = ["ai_trading", "algotrading", "private"]
assert [p["id"] for p in reddit.search(fake_archive, "edge", subs, "comments", "all", 50)] == ["p2", "p3", "p1"]
assert [p["id"] for p in reddit.search(fake_archive, "edge", subs, "top", "all", 2)] == ["p1", "p3"]

md = reddit.to_markdown(reddit.fetch_thread(archive_get, "abc"))
order = [md.index(f"u/u_{c}") for c in ("c2", "c4", "c1", "c5", "c3")]
assert order == sorted(order), md
assert "    - **u/u_c4**" not in md and "  - **u/u_c4**" in md and "    line two" in md, md
md = reddit.to_markdown(reddit.fetch_thread(archive_get, "abc", top=1))
assert "## Top 1 comments" in md and "u/u_c4" in md and "u/u_c1" not in md, md
try:
    reddit.fetch_thread(archive_get, "gone")
    raise AssertionError("missing thread should raise")
except RuntimeError:
    pass
print("ok: partial search results, merge and sort, top comments first, markdown")
