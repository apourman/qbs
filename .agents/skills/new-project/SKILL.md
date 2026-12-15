---
name: new-project
description: Start a new project powered by qbs in the current folder, with Git, `qbs init`, the project structure, a private Forgejo repository with CI, and its first backlog items, then work the first item with `backlog-session`. Use when the user wants to start, create, or set up a new project or repository.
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

## 4. CI and the first commit

Write `.forgejo/workflows/check.yml` to run the repository's test command,
which includes `sh tools/check-structure.sh`, on every push and pull request:

```yaml
on: [push, pull_request]
jobs:
  test:
    runs-on: docker
    steps:
      - uses: actions/checkout@v4
      - run: <the repository's test command>
```

`runs-on: docker` is the label the `shared.infra.forgejo_runner` runner
serves; its jobs run in a Node.js on Debian image, so add the language's
setup action (`actions/setup-go@v5`, `actions/setup-python@v5`) before the
test step when the package needs another toolchain.

Commit everything as `chore: start the project`. It is the one commit that
lands on `main` without a pull request, since the forge has nothing to open
one against yet. Done when `git status --short` is empty.

## 5. Forgejo

When `git config forgejo.url` prints nothing, ask the user for Forgejo's web
URL (`http://localhost:3000` for a Forgejo on this machine) and set it with
`git config --global forgejo.url <url>`, so later projects skip the question.
The token is the one in `forgejo.md`'s **Setup**, which needs the **user**
scope as well as **repository** to create repositories.

Create the repository, then push `main` and the staging branch:

```bash
jq -n --arg name <name> '{name: $name, private: true, default_branch: "main"}' | $F POST /api/v1/user/repos | jq -r .ssh_url
git remote add origin <the ssh_url it printed>
git push -u origin main
git push origin main:next
```

A 403 means the token lacks the user scope: send the user to **Setup** for a
new one. A 409 means the name is taken: ask for another.

Done when `$F GET '' | jq -r .default_branch` prints `main` and
`git ls-remote origin main next` lists both branches.

## 6. GitHub backup copy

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

## 7. First items

Log each first feature from the interview as a backlog item with
`backlog-add`, then invoke `backlog-session` (with the Skill tool) to work the
first of them.
