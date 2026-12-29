# "What's new" on a release

How the text of a qbs release on GitHub begins, for a program that shows people what a
release brings. It is Markdown, in the `body` field of GitHub's release API:

```markdown
## What's new

- qbs now shows its version at the foot of the side list.
- One command updates every part of qbs.

## New

- **The patch notes.** …

## [0.76.0](https://github.com/apourman/qbs/compare/v0.75.0...v0.76.0) (2026-12-30)
```

| Part | Agreement |
| --- | --- |
| The heading | The first line, exactly `## What's new`, with a straight apostrophe. |
| The sentences | One to three lines that start with `- `. Each is one sentence for people who use qbs, in plain text without Markdown, of at most 200 characters. |
| The end | The next line that starts with `## `, or the end of the text. |

What follows, the patch notes and then the list of commits, is for people to read on GitHub.
Its headings can change.

## Reading it

- A release may lack this part: older ones do, as does a hotfix, and a new release for its
  first minutes. Then there are no sentences to show; do not take others from the rest.
- The text comes from the internet and people can edit it by hand. Show the sentences as
  plain text, never as Markdown or HTML, no more than three, and cut one that is too long.
- Lines may end in `\r\n`, as they do after an edit on GitHub's page.

## Writing it

The release is published by itself, and the text is added after that, when a person has seen
it: see [CONTRIBUTING.md](../CONTRIBUTING.md#releases).
