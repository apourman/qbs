---
name: ship-staged
description: Ship work through a long-lived staging branch (`next` by default). Squash-merge a feature branch into staging, promote staging to the default branch with a merge commit and published patch notes, or hotfix the default branch, each through a GitHub or Forgejo pull request. Use when the user wants to ship, promote, release, or hotfix a branch.
---

# ship-staged

```
master ◄── merge-commit PR ── next ◄── squash PR ── feature branch ◄── local merges ── ticket worktrees
```

- **Default branch**: what releases. Read it with
  `gh repo view --json defaultBranchRef -q .defaultBranchRef.name`.
- **Staging branch**: `next` unless the user names another. Long-lived; holds
  finished features waiting for the next release.
- **Feature branch**: one integration branch per feature, cut from
  `origin/<staging>`. Ticket worktrees merge into it locally through the
  implement and goal flows; it reaches staging as exactly one squash commit.
- **Forge**: picked by the host of `git remote get-url origin`. On
  `github.com`, run the `gh` commands below as written. Any other host is a
  Forgejo: read [forgejo.md](forgejo.md) before Preflight and use its
  equivalent wherever a `gh` command appears.

Each squash commit on staging becomes one changelog entry once staging is
promoted, so its title is a conventional commit describing the whole feature.

Pick the action from the request: **Ship** a feature branch into staging,
**Promote** staging to the default branch, **Hotfix** a branch straight to
the default branch.

## Preflight

```bash
git status --short --branch
git worktree list
gh auth status
git fetch origin
```

The branch being shipped is clean and fully committed. Show any uncommitted
changes and ask before committing them. If `origin/<staging>` does not exist,
offer to create it from `origin/<default>` and push it. If
`git merge-base --is-ancestor origin/<default> origin/<staging>` fails,
staging is missing work from the default branch, such as a release commit or
a hotfix. Resync staging (below) before continuing when it would fast-forward
or the action is a Promote; otherwise ask, since a hotfix can wait for the
next promotion.

## Stay current

The branch this session works on stays merged up with its base and the
default branch the whole time, not only at ship time. Sync when work starts,
before each live-test hand-off, before the final review, before pushing, and
before merging:

```bash
git fetch origin
git merge origin/<staging>   # skip for a Hotfix
git merge origin/<default>
```

Staging can lag the default branch until it is resynced, so merge both. Merge,
never rebase: rebasing would force-push the branch and break ticket
worktrees, and the squash at ship time discards the merge commits. The one
exception is after staging itself was rebased (Resync staging step 5). On
conflicts, stop and report; once they are resolved, rerun the final review if
it already ran. After a merge that brought anything in, rerun the
repository's tests. Do this without asking; it touches only this branch.

Sync only the session's own branch. Other feature branches keep themselves
current when their own sessions work on them, so never merge into them or
offer to.

## Explain the work

For the whole session, including every `backlog-session` step: each time you
tell the user what was done, why, or what a finding means, invoke `explain`
(with the Skill tool) and write for the least technical person in the room,
someone who has never seen this code and knows none of its terms. That covers
progress and blocked reports, the live-test hand-off, review findings, and the
final report.

Commands, URLs, and paths stay exact beside the explanation. Commit messages,
pull request bodies, and patch notes keep their own formats.

## Delegate routine stretches

By Ship the conversation is long, and every turn re-reads all of it. Hand
these stretches to a fresh subagent on the cheapest model that does them
reliably (Haiku in Claude Code; Sonnet for `review-security`):

| Stretch | The subagent | Reports back |
|---|---|---|
| Ship step 1 | runs `update-docs` for the feature, edits left uncommitted | files changed; that `update-readmes` ran; pages republished or still needing it |
| Final review | runs `ponytail-review` or `review-security`, one subagent each | the findings |
| Ship steps 6–8, once the user approves the merge | merges, then does steps 7 and 8 | merge commit, waiting features, shared-context changes, step 9 candidates |

Brief it with the skill to run, the worktree path, the branch, the base, the
pull request number and approved head SHA where they apply, and the report
above. It works only inside that brief: anything else, such as a conflict, a
failed check, a moved head, or a question for the user, it stops and reports.
The asks stay in this session, and so do merges into the default branch,
force-pushes, and deletions. Explain its report to the user as usual. Where
subagents are unavailable, do the stretch inline.

## Ship

1. Run the `update-docs` skill for the feature's work in a subagent
   (**Delegate routine stretches**), so repository docs reach staging in the
   same pull request. Editing docs by hand does not replace it: the skill
   also walks `.artifacts/index.md` and republishes stale pages, which hand
   edits miss. If the report does not say `update-readmes` ran, run it
   yourself. Show `git diff --stat` of the doc changes and ask before
   committing them to the feature branch.
2. Stay current (above), run the repository's tests, then run the final
   review (below), so the user live-tests reviewed code.
3. Hand the branch to the user for live testing. Nothing is pushed and no
   pull request exists yet.
   1. Set up the environment yourself, so the user only has to test:
      install dependencies, build, run migrations or seed data, and start
      any servers or watchers in the background (the `run` skill covers
      launching the app). Check each one is up, for example by hitting its
      URL or reading its log. Ask first for anything you cannot or should
      not do alone: secrets, paid or external services, a device, or a
      step that touches shared data. Keep a list of everything you
      start or create: process IDs, containers, ports, temporary
      databases, seeded data, and generated files.
   2. Give the user a checklist: the branch and worktree path; what is
      already running, with its URLs, ports, and log locations; any login
      or test data; anything left for them to do, with exact commands; what
      to try, covering the behavior the feature adds and anything nearby it
      could break; and how to stop what you started.
   3. Stop and wait. Passing tests do not replace this gate;
      only the user's explicit approval opens it. When they report a
      problem, fix it, commit, stay current, rerun the tests, restart what
      the fix affects, and hand off again.
   4. Tear down everything on your list once the hand-off ends, whether
      the user approves it, abandons it, or the session stops early: stop
      processes and containers, drop temporary databases and seeded data,
      and delete generated files that are not part of the change. Check
      that the ports are free and `git status` shows only the change, then
      tell the user what you removed and anything you left running at
      their request.
4. Stay current. If anything was committed since the final review (fixes
   from the live test), rerun it on the approved branch. If its fixes
   change behavior the user tested, ask whether to hand off again.
5. Stay current, then push and open the pull request:

   ```bash
   git push -u origin HEAD
   gh pr create --base <staging> --title "<type>: <feature summary>" --body-file <body>
   ```

   Title: one conventional commit that sums up everything the branch ships,
   written from `git log origin/<staging>..HEAD` and the diff. Reuse a
   commit subject only when the branch has a single commit; otherwise it
   names one step, not the feature.

   Body: a `## Summary` (why the feature exists, what it delivers) and a
   `## Changes` list. Add `## Not judged by a person` only when the work
   holds something an agent ran but could not judge, such as how it looks
   or feels or its wording: what to look at, as the backlog item's findings
   name it, and that item, which holds any captured screenshots or output.
   The body becomes the squash commit's body, so no line
   after a blank line may start with a conventional type (`feat: `,
   `fix(scope): `): release-please splits the message there into an extra
   changelog entry.
6. Show the pull request URL and title, and ask before merging. If
   anything was committed after the final review (a CI fix, pull request
   feedback), rerun the review, then push its fixes. If the base moved
   since the push, stay current and push again. Then merge with the pull
   request's current title and body as the squash commit's message, so
   GitHub does not fill the body with the branch's commit list. From here
   through step 8 runs in a subagent (**Delegate routine stretches**); a
   Hotfix merges here and delegates steps 7–8. The merge happens only when
   the checks pass and
   `gh pr view <number> --json headRefOid` equals the approved head SHA:

   ```bash
   gh pr checks <number> --watch > /dev/null; echo "checks exit $?"
   gh pr view <number> --json body -q .body | gh pr merge <number> --squash --delete-branch --subject "$(gh pr view <number> --json title -q .title) (#<number>)" --body-file -
   ```

7. Report the features now waiting on staging:
   `git log --oneline --no-merges origin/<default>..origin/<staging>`.
8. Record the merge in shared context: invoke `update-docs` again, limited
   to `.specs/`, `.backlog/`, `.research/`, and `.artifacts/`, so pages that
   list what waits on staging pick up this pull request. Mark the feature's
   backlog items `done` with the pull request link. Repository
   docs already shipped in step 1. In the final report, say that both
   `update-docs` runs happened, or which one was skipped and why, and name
   what the pull request lists under `## Not judged by a person`.
9. Clean up. Candidates are the feature branch's worktree and the ticket
   worktrees whose branches are merged into the feature branch
   (`git branch --merged <feature>`). A squash merge hides the feature branch
   from `git branch -d`, so a candidate qualifies only when all hold:
   - `gh pr view <number> --json state,headRefOid` shows `MERGED`, and the
     feature branch tip equals `headRefOid`.
   - `git -C <worktree> status --porcelain` is empty.
   - The worktree was created for this feature; other sessions' and tools'
     worktrees stay.

   List the qualifying worktrees and branches, ask once, then run
   `git worktree remove <path>` and `git branch -D <branch>` for each. The
   worktree this session runs in stays: tell the user to archive the session
   so its host removes it. If anything from the live test is still
   running, stop it now.

## Final review

It must cover the head that merges. Review everything the branch adds over
its base. A clean Stay current merge leaves that unchanged, so it needs no
rerun; a merge with resolved conflicts does. Run `code-review`,
`ponytail-review`, and `review-security` on the changes since
`origin/<staging>` (the default branch for a Hotfix), in parallel:
`code-review` here with the Skill tool, since it starts its own review
agents, and the other two in subagents (**Delegate routine stretches**).
Show the three reports side by side, then
ask which findings to fix. Commit the fixes to the branch and rerun the
repository's tests. If a skill is unavailable, say so and continue with the
others. In the final report, say which reviews ran and what was fixed or
deferred.

## Promote

1. Resync staging (below) so it contains every commit on the default branch.
2. List the waiting features with the `git log` from Ship step 7. Stop if
   there are none.
3. Audit staging: in the worktree from **Resync staging**, with `HEAD` at
   `origin/<staging>` and no local changes, invoke `security-audit` (with the
   Skill tool). Show its findings and ask which to fix. Accepted findings stay
   in the audit report and out of the pull request and patch notes. If the
   skill is unavailable, stop and say so.

   Fixes reach staging through **Ship**, then Promote restarts, so the audit
   covers the commit being promoted.
4. Write the patch notes (below).
5. Open the pull request with a fixed, non-conventional title:

   ```bash
   gh pr create --base <default> --head <staging> --title "Promote <staging> to <default>" --body-file <body>
   ```

   GitHub copies this title into the merge commit, and release tools such as
   release-please turn a `feat:` or `fix:` title into an extra changelog
   entry. Body: the waiting features, one per line, and the patch notes
   link.
6. Ask before merging. If `origin/<staging>` has moved since the audit, rerun
   it first. Then merge with a merge commit, which keeps each
   feature commit visible to the release tooling:

   ```bash
   gh pr checks <number> --watch
   gh pr merge <number> --merge
   ```

   If the repository disallows merge commits, stop and tell the user.
7. Resync staging.
8. If release-please (or similar) opens a release pull request, tell the user
   to check that each feature appears once in its changelog before merging
   it, and to resync staging after it merges.

## Patch notes

Promote only: a Ship into staging or a Hotfix writes none.

1. Find the last release: `git describe --tags --abbrev=0 origin/<default>`.
   The range is `<tag>..origin/<staging>`; if the command finds no tag, use
   `origin/<staging>` alone and call the range "all history".
2. Gather every change in the range, including hotfixes already on the
   default branch: `git log --no-merges --format='%h %s' <range>`, plus
   `gh pr view <number> --json title,body` for the pull requests those
   commits name.
3. Load `artifact-design`, then write
   `.artifacts/releases/<YYYY-MM-DD>-<staging>-to-<default>.md` in the
   primary checkout, for people who use the project rather than its
   maintainers. A `# Patch notes` heading with the date, the range, and the
   page version (`v1`, bumped on each edit), then `## New`, `## Improved`,
   and `## Fixed`, leaving out empty sections. One plain-language bullet per
   change, saying what users can now do or what no longer goes wrong, ending
   with its pull request link, or its commit link when it has no pull
   request. Rewrite commit titles; never paste them. Leave out changes
   nobody outside the repository notices (tests, CI, refactors, chores).
4. Show the notes and ask for changes.
5. Publish them as a Claude Artifact: this skill asks for a Markdown
   artifact, so publish the `.md` file itself. When `.artifacts/index.md`
   already lists the file, read the live version first, keep the newer
   copy, and republish to its URL. Add or update its index line: title,
   path, "patch notes for this promotion", URL, owning account, and
   version. If the Artifact tool is unavailable, update the local file and
   its index version, and say it needs publishing from the owning account.

## Hotfix

Cut the branch from `origin/<default>`, then follow Ship with the default
branch in place of staging throughout. After it merges, ask whether staging
needs the fix now (to test with it, or because it would conflict), and resync
staging only if so; otherwise the next promotion brings it in.

## Resync staging

Run after a promotion or a release commit lands on the default branch, and
after a hotfix as Hotfix says. Never merge the default branch into staging:
staging fast-forwards or is rebased onto it. Use the worktree where staging is
checked out (`git worktree list`), or add a temporary one, with no local
changes. Bring it level with the remote, then check `git rev-parse <staging>`
equals `git rev-parse origin/<staging>`. If the merge fails or they differ,
local staging holds unpushed work: stop and report.

```bash
git fetch origin
git merge --ff-only origin/<staging>
```

If `git merge-base --is-ancestor origin/<staging> origin/<default>` succeeds,
staging holds nothing of its own, as after a promotion. **Fast-forward** it:

```bash
git merge --ff-only origin/<default>
git push origin <staging>
```

If it fails, **rebase**. Below, `<old>` is the SHA from
`git rev-parse origin/<staging>` and `<base>` the SHA from
`git merge-base <old> origin/<default>`; write the SHAs into each command.

1. List what is built on staging's own commits, apart from staging itself:
   feature branches and ticket worktrees, from
   `git branch -a --contains $(git rev-list origin/<default>..<old> | tail -1)`
   and `git worktree list`.
2. Rebase. Merge commits, and commits whose change the default branch
   already has, are dropped; that is expected. On conflicts,
   `git rebase --abort`, then stop and report.

   ```bash
   git rebase --onto origin/<default> <base> <staging>
   ```

3. Check the result: every file `git diff --name-only <old> <staging>` lists
   must also be in `git diff --name-only <base> origin/<default>`. The first
   list is empty when `<old>` already held the default branch's work. If any
   other file shows, the rebase changed staging's own work: restore it with
   `git reset --hard <old>`, then stop and report.
4. Show the step 1 list and `git diff --stat <old> <staging>`, ask, then push:

   ```bash
   git push --force-with-lease=<staging>:<old> origin <staging>
   ```

5. Each branch from step 1 still holds the old copies of staging's commits, so
   a Stay current merge of the new staging can conflict. Move it instead,
   asking before each branch and leaving other sessions' branches to their
   owners. Run it in the worktree where the branch is checked out, if any:

   ```bash
   git rebase --onto origin/<staging> <old> <branch>
   git push --force-with-lease origin <branch>   # only if it was pushed
   ```

## Safety rules

- Never push or open a pull request for a Ship or Hotfix before the user
  approves the live test.
- Never merge a Ship or Hotfix whose head the final review has not covered.
- Never merge a Promote whose staging tip the security audit has not covered.
- Never merge the default branch into staging; Resync staging says how.
- Ask before every merge into staging or the default branch, any force-push,
  and deleting branches or worktrees.
- Stop on conflicts or failed checks and report the state, after tearing
  down anything the live test started.
- Preserve unrelated user changes.
