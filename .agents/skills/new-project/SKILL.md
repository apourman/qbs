---
name: new-project
description: Start a new qbs project in the current folder. Use when the user wants a new project or repository.
---

# new-project

Turns the folder the session runs in into a new project powered by qbs, hosted
on the user's Forgejo and shipped through `ship-staged`. Each step ends on a
done-check. A run that stopped part-way is rerun from the top, skipping every
step whose done-check already holds.

`F` below is the Forgejo API helper that `ship-staged` keeps beside this
skill; read its [`forgejo.md`](../ship-staged/forgejo.md) for how it reports
failures:

```bash
F="sh <this skill's directory>/../ship-staged/forgejo-api.sh"
```

## 1. Interview

When the folder already has commits, go on only if its first commit is this
skill's `chore: start the project`; otherwise it is an existing project, so
stop and point the user to `project-structure`'s Adopt mode.

Ask for whatever the user has not already said:

- the name, which also names the Forgejo repository (default: the folder's
  name);
- what the project is, in a sentence or two;
- its packages and their languages, often just one;
- its first features: the first things it should do.

Done when each has an answer.

## 2. Repository

```bash
git init -b main
qbs init
```

Done when `git symbolic-ref --short HEAD` prints `main` and `docs/agents/`
exists.

## 3. Structure

Run `project-structure` (with the Skill tool) in New mode, giving it the
interview's packages, languages, and features. Done when its own done-check
holds.

## 4. First commit

Commit everything as `chore: start the project`. It lands on `main` without a
pull request, since the forge has nothing to open one against yet. Done when
`git status --short` is empty.

## 5. Forgejo

```bash
qbs save <name>
git push origin main:next
```

`qbs save` creates a private repository in the Forgejo that qbs works with,
pushes `main`, and sets `origin` to the address that this computer pushes to
with no further questions: SSH for a Forgejo of the user's own on Linux, and
otherwise the web address with qbs's own sign-in. Run it again after a failure.

When it says that Forgejo is not connected, send the user to `qbs app`'s Setup,
which offers the Forgejo that comes with qbs or connects one of their own, and
wait. When it says that Forgejo does not answer, the one that comes with qbs
runs only while `qbs app` does: start it. Do not add `origin` by hand.

`ship-staged` talks to Forgejo with `$F`, which reads `git config forgejo.url`
and the token that Setup saved. Done when `$F GET '' | jq -r .default_branch`
prints `main` and `git ls-remote origin main next` lists both branches.

## 6. CI

`$F GET '' | jq .has_actions` says whether this Forgejo runs workflows. The one
that comes with qbs runs none: on `false`, write no workflow file, and promise
the user no checks on a push.

On `true`, write `.forgejo/workflows/check.yml` to run the repository's test
command, which includes `sh tools/check-structure.sh`, on every push and pull
request:

```yaml
on: [push, pull_request]
jobs:
  test:
    runs-on: docker
    steps:
      - uses: actions/checkout@v4
      - run: <the repository's test command>
```

`runs-on: docker` is the label the Forgejo runner serves; add the language's
setup action (`actions/setup-go@v5`, `actions/setup-python@v5`) before the
test step when the package needs a toolchain the runner image lacks. Commit it
as `chore: run the tests on every push`. While it is the one commit that
`origin/main` lacks, it needs no pull request either:
`git push --atomic origin main main:next`, which moves both branches or neither.
Otherwise, or when that push is refused, ship it with `ship-staged`.

Done when `has_actions` is `false`, or `origin/main` and `origin/next` both
have the workflow file.

## 7. GitHub backup copy

Offer a private GitHub repository as a backup copy, telling the user what
`forgejo.md`'s **Mirror to GitHub** says it means. On a yes, ask which GitHub
account or organization owns it, then:

```bash
gh repo create <owner>/<name> --private
git remote add github https://github.com/<owner>/<name>.git
```

and run that section's steps. On a no, run `git config forgejo.mirror no`, so
`ship-staged` does not offer it again. Done when that section's own check
holds, or `forgejo.mirror` is `no`.

## 8. First items

Log each first feature from the interview as a backlog item with
`backlog-add`, then invoke `backlog-session` (with the Skill tool), naming the
first item so it works that one. Done when the `items/` folder in the one that
`qbs notes backlog` prints holds one item per feature and `backlog-session` has
started.
