# The desk of a worker

How the qbs in a worker's sandbox asks the one on the computer to read or write a backlog item. Both
are of one version, so this may change with any release. [ADR 0006](../docs/adr/0006-workers.md) says why.

1. The qbs inside writes `<name>.ask` in `~/.qbs-desk/`, whole at once. The name is of up to 40 letters and digits.
2. A script prints it as one line, the name and then the question, and qbs outside reads that.
3. The answer comes as `<name>.answer`. Without one within 30 seconds, nothing was written.

A question, of at most 1 MB:

```json
{"do": "get", "item": {"id": "012-crane"}}
{"do": "save", "item": {"id": "012-crane", "version": "…", "title": "…", "body": "…"}}
```

`item` maps the fields of an item to text. `save` takes all of them, and logs a new item when there is no `id`.
The answer has one of these:

```json
{"item": {"id": "012-crane", "version": "…"}}
{"refused": "why not, for whoever asked"}
{"missing": true}
```

Anything in the sandbox can ask. So the qbs outside trusts nothing in a question, and names no path of the
user's in an answer.
