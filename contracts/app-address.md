# The address line of `qbs app --address`, contract 1

What qbs tells a program on the same computer that shows qbs's page itself, such as
a window of its own.

## Asking

```sh
qbs app --address <folder>
```

`<folder>` is the folder of projects, as an absolute path. qbs finds the qbs of the same
user that already runs for that folder, or becomes it. It opens no window and no browser.

qbs uses programs on its `PATH`, such as `git`, so start it with the user's usual
environment, as a login shell gives it.

## The line

qbs prints one line of JSON on standard output, in UTF-8, ending in a newline, and
nothing else there. A login shell that started it may print lines of its own first, so
take the first line that is a JSON object with a `contract` field.

```json
{"contract":1,"address":"http://qbs.localhost:4318/?ticket=…","started":"2026-12-28T10:15:30.123456789Z","problem":""}
```

| Field | Type | Meaning |
| --- | --- | --- |
| `contract` | number | The number of this agreement: `1`. |
| `address` | string | Lets one browser in, once. |
| `started` | string | When that qbs started, as an RFC 3339 time in UTC. It tells one run from the next. |
| `problem` | string | `""`, or a sentence for the user. |

**`address`.** Have the browser or web view open it as a page, within 10 minutes. Do not
fetch it first, which would use it up, and do not build or change one. The browser is then
let in by a cookie, until that qbs stops. The pages of qbs are those with the scheme, host
and port of `address`. After an update from its page, qbs starts anew in the same process and at the
same address, and that page then moves itself to a new address of this kind.

**`started`.** Compare it as text. When it equals the one of the page you already show,
that browser is still let in, so you may leave the page as it is. When it differs, qbs
was started again: open the new `address`.

**`problem`.** When it is not empty, show it to the user as it is, in place of the page:
`address` will not open in their window. An example is WSL's `consomme` networking, under
which qbs refuses every browser in Windows.

## The process

| What happened | Standard output | The process |
| --- | --- | --- |
| A qbs ran already | The line | Ends with status 0. |
| None ran | The line | Is qbs from now on, and runs until it is stopped, such as by a newer qbs. An update from its page puts a newer qbs in the same process, which prints no line. |
| qbs cannot start | No line | Ends with a status other than 0. Standard error says why, for the user. |

So read the line without waiting for the process to end. Do not kill it, or what you
started it with. Your program may end, and close its end of the output: qbs goes on.

## Later versions

A field may be added under the same number, so ignore fields you do not know. The number
goes up only when a field is removed or means something else, and `contract` and `problem`
stay in every version. A later qbs keeps to number 1. Should it ever stop, `problem` says
to run `qbs app --icon` again. A program that reads a number it does not know shows
`problem`, or, when that is empty, tells the user to run `qbs app --icon` again.
