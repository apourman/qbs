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
  `origin/<staging>`. Ticket worktrees, when a feature has any, merge
  into it locally; it reaches staging as exactly one squash commit.
- **Forge**: picked by the host of `git remote get-url origin`. On
  `github.com`, run the `gh` commands below as written. Any other host is a
  Forgejo: read [forgejo.md](forgejo.md) before anything fetches, pulls or
  pushes, Preflight included, and use its equivalent wherever a `gh` command
  appears.

Each squash commit on staging becomes one changelog entry once staging is
promoted, so its title is a conventional commit describing the whole feature.

`<backlog>`, `<specs>` and `<artifacts>` below stand for the folders that
`qbs notes backlog`, `qbs notes specs` and `qbs notes artifacts` print.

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

The branch being shipped is clean and fully committed. Commit this session's
own uncommitted work without asking; show any uncommitted changes the session
did not make and ask before committing them. If `origin/<staging>` does not exist,
offer to create it from `origin/<default>` and push it. If
`git merge-base --is-ancestor origin/<default> origin/<staging>` fails,
staging is missing work from the default branch, such as a release commit or
a hotfix. Resync staging (below) before continuing when it would fast-forward
or the action is a Promote; otherwise ask, since a hotfix can wait for the
next promotion.

## Stay current

The branch this session works on stays merged up with its base and the
default branch the whole time, not only at ship time. Sync when work starts,
before a live-test hand-off, before the final review, before pushing, and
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
conflicts, stop and report; once they are resolved, review that merge if the
final review already ran (**Later commits**). After a merge that brought
anything in, rerun the repository's tests. Do this without asking; it touches
only this branch.

A Stay current merge is **clean** when it carries nothing of its own: its
second parent is in `origin/<staging>` or `origin/<default>`, and its tree is
exactly what git builds from its two parents, so no conflict was resolved
and nothing was edited inside it:

```bash
test "$(git rev-parse <merge>^{tree})" = "$(git merge-tree --write-tree <merge>^1 <merge>^2)"
```

Sync only the session's own branch. Other feature branches keep themselves
current when their own sessions work on them, so never merge into them or
offer to.

## Wait once

Every look at a command that still runs reads the whole conversation again, so
wait for tests and checks once, however long they take. Run them as one
background command that prints only failures; `<log>` is a new file outside
the worktree:

```bash
( <command> ) > <log> 2>&1; s=$?; { [ $s = 0 ] || tail -n 50 <log>; echo "exit $s"; } | tee <log>.end
```

Then do nothing until it wakes you. Two cases wait in the foreground instead:

- **A subagent in Claude Code** waits in spells under five minutes, since its
  prompt cache lasts no longer: `<seconds>` is 170, as a call of over three
  minutes is moved to the background.
- **Where nothing can wake you, or your turn has to stay open**, as in an item
  session of `backlog-dispatch`, each wait is as long as the harness allows.

```bash
timeout <seconds> sh -c 'until grep -qs "^exit " "$0"; do sleep 2; done' <log>.end && cat <log>.end || echo "still running"
```

Set the call's own time limit above `<seconds>`, and repeat the line only while
it prints `still running`. A pull request's checks run elsewhere, so their own
command is the wait:
`gh pr checks <number> --watch > /dev/null; echo "checks exit $?"`, in the
background, or in the foreground with `timeout <seconds>` in front, where exit
124 means they still run.

While building, run only the tests the change touches. Run the whole suite, or
the repository's gate, once before Ship, and again wherever **Stay current** or
a step of Ship asks for it.

## Delegate Ship

By Ship the conversation is long, and every turn re-reads all of it, so
Ship runs in one fresh subagent on Sonnet (in Claude Code; elsewhere the
cheapest model that does it reliably). Where subagents are unavailable, the
main conversation runs Ship inline.

The main conversation first runs Preflight and, when the session has one,
step 3's live test, since a subagent cannot wait on the user. It then hands
Ship to the subagent, which runs every other step, from step 1 to the final
report.

**Brief.** The worktree path, the primary checkout's path, the folder that
`qbs notes` prints (for the shared context), the branch, the base (`origin/<staging>`, or `origin/<default>`
for a Hotfix), the backlog items the branch works, whether a live test was
approved, and the report it owes: the final report, or at a stop, what
stopped it and where (step, command, file), the head SHA, the reviewed head,
how many rounds of review had something to fix, the pull request number, and
what is pushed. Either way it lists every path it or its agents created outside
the worktree.

**It may** push the feature branch, open the pull request, merge it into
staging, delete its remote branch, run `update-docs` and commit its changes,
mark items `done`, and remove this feature's qualifying ticket worktrees and
branches (step 9). It starts the review agents itself, and they keep their own
models.

**It stops and reports** on a conflict (leaving the merge in progress), a
failed check, a moved head, a stop of the final review (a stop row of its
table, or the third round with something to fix), or anything outside its
brief. Force-pushes, merges into the default branch, and every ask stay in the
main conversation: wherever Ship says to ask, the subagent stops and reports
instead.

**At a stop**, the main conversation fixes a failed check, or resolves a
conflict with `resolving-merge-conflicts`, reruns the tests, commits, and
hands Ship back: to the same subagent where the harness allows, otherwise
to a fresh one with the brief and the stop report. It makes at most two
such attempts per Ship. A third failure, or any other stop, goes to the
user; once they answer, Ship is handed back.

**At the final report**, the main conversation runs **Session cleanup**
(below), then relays the report, adding what the cleanup removed and kept, and
what its live test started and tore down.

## Ship

1. Run the `update-docs` skill for the feature's work, so repository docs
   reach staging in the same pull request. Editing docs by hand does not
   replace it: the skill also walks the project's artifacts and republishes
   stale pages, which hand edits miss. If it did not run `update-readmes`,
   run that too. Commit the doc changes to the feature branch without asking;
   the final report lists them.
2. Stay current (above), run the repository's tests, then run the final
   review (below), so the merge covers reviewed code. Where the repository's
   gate runs only the suites the branch's changes can reach, that is enough,
   since Promote runs every suite on staging; a Hotfix skips Promote, so it
   runs every suite.
3. Only when the user asked for a live test, or a backlog item the branch
   works is tagged `live-test`, hand the branch to them for live testing;
   otherwise there is none, since the automated checks are the gate. The
   main conversation runs this step before Ship goes to the subagent
   (**Delegate Ship**), so nothing is pushed and no pull request exists yet.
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
4. After a live test, if a final-review fix changed behavior the user
   tested, ask whether to run the live test again before pushing.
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
6. Merge into staging without asking. If anything was committed after the
   final review (a CI fix, pull request feedback), review it as **Later
   commits** says, then push its fixes. If the base moved since the push, stay
   current and push again. Wait for the checks as **Wait once** says. Then
   merge with the pull request's current title and body as the squash commit's
   message, so GitHub does not fill the body with the branch's commit list. A
   Hotfix stops here as **Hotfix** says. The merge happens only when the checks
   pass and the head, `gh pr view <number> --json headRefOid`, equals the
   reviewed head SHA, or every commit after that SHA on the branch's own line
   (`git rev-list --first-parent <reviewed>..<head>`) is a clean Stay
   current merge (above). Pass that head to the merge, so it fails if the
   head moves again:

   ```bash
   gh pr view <number> --json body -q .body | gh pr merge <number> --squash --match-head-commit <head> --subject "$(gh pr view <number> --json title -q .title) (#<number>)" --body-file -
   state=$(gh pr view <number> --json state -q .state)
   if [ "$state" = MERGED ]; then git push --force-with-lease=<branch>:<head> origin --delete <branch>
   else echo "remote branch kept: pull request state is '$state', not MERGED"; false; fi
   ```

   The last lines delete only the remote branch: `gh`'s `--delete-branch` also
   switches the checkout to staging, which fails when another worktree holds
   it. The local branch waits for **Session cleanup**. `stale info` means
   commits were pushed after the merge: keep the remote branch and report them.
   `remote ref does not exist` means the repository already deleted it.

7. Report the features now waiting on staging:
   `git log --oneline --no-merges origin/<default>..origin/<staging>`.
8. Record the merge in shared context: invoke `update-docs` again, limited
   to the project's notes, so pages that list what waits on staging pick up
   this pull request. Mark the feature's backlog items `done` with the pull
   request link. Repository docs already shipped in step 1.
9. Clean up the ticket worktrees whose branches are merged into the feature
   branch (`git branch --merged <feature>`). For each that **qualifies**,
   save what removal would lose (Session cleanup step 1), then, without
   asking, run `git worktree remove <path>` and `git branch -D <branch>`.
   Leave the feature branch and its worktree to the main conversation, which
   may be running in it.
10. Give the final report (below). When Ship runs inline, run **Session
    cleanup** first; a Ship subagent only reports, as **Delegate Ship** says.

## Session cleanup

The main conversation runs this itself, so the session leaves nothing on the
disk: before Ship's final report goes to the user, and when `backlog-session`
hands an item back.

A squash merge hides the feature branch from `git branch -d`, so a worktree
**qualifies** for removal only when all hold:

- `gh pr view <number> --json state,headRefOid` shows `MERGED`, and the
  feature branch tip equals `headRefOid`.
- `git -C <worktree> status --porcelain` is empty.
- The worktree was created for this feature; other sessions' and tools'
  worktrees stay.

A hand-back has no pull request, so the first condition does not apply there:
the branch keeps the commits.

1. Stop what this session still has running in the worktree. Then save what
   the next steps would lose: anything a backlog item links to becomes that
   item's asset, with the link pointed at it. Removing a worktree deletes its
   ignored files without a warning, so read
   `git -C <worktree> status --porcelain --ignored`, looking inside each
   ignored directory that is not build output. Copy into the primary checkout
   any file it lacks that the user would miss, and a note written to the
   worktree by mistake into the folder that `qbs notes` prints for its kind.
   Name each in the report. When such a file differs from the copy already
   there, such as an edited `.env`, overwrite neither: keep the worktree and
   say why. Leave a `.closing.md`, or the closing file this session's brief
   names, where it is, for the `backlog-dispatch` session that applies it.
2. Who made a worktree decides who removes it. Go through the feature branch's
   and, when it is another one, the one this session started in:
   - **This session added or entered it**, having started somewhere else: go
     back to the primary checkout, with `ExitWorktree` and `keep` after an
     `EnterWorktree` (its `remove` refuses a squash-merged branch), otherwise
     with `cd`. If the worktree qualifies, run `git worktree remove <path>`,
     then `git branch -D <branch>` when the branch is merged, without asking.
   - **This session started in it**: the host made it, and removes it once the
     session is archived, so it and its branch stay. Delete its build output,
     which is the ignored directories a build or package manager fills, such
     as `target/`, `node_modules/` or `dist/`; `-X` spares tracked files:
     `git -C <worktree> clean -fdX -- <directory>...`. Then tell the user to
     archive the session, unless a `backlog-dispatch` session started it: that one
     archives it, and removes the worktree and branch where the host keeps them.
   - **It is the primary checkout**: it stays. After a Ship or Hotfix, never a
     hand-back, when it has the feature branch checked out and meets the first
     two conditions, switch it to the branch the pull request merged into
     (staging, or the default branch after a Hotfix): `git switch <base>`, or
     `git switch --detach origin/<base>` when another worktree holds it. Then
     run `git branch -D <branch>`.

   Keep a worktree that does not qualify, and say why.
3. Delete what this session and its agents wrote to the scratch directory, and
   any copy of the project or its data they made elsewhere, such as in the
   Windows Temp folder under WSL. Delete only paths this session created, each
   by its full path; a copy that is a worktree goes with `git worktree remove`.

## Final review

It must cover the head that merges. The **full review** reads everything the
branch adds over its base; **Later commits** covers what is committed after it,
the fixes of each review included. Run `code-review`, `ponytail-review`, and
`review-security` on the changes since `origin/<staging>` (the default branch
for a Hotfix), in parallel: `code-review` with the Skill tool, since it starts
its own review agents, and the other two in subagents of their own:
`ponytail-review` on Haiku and `review-security` on Sonnet (in Claude Code;
elsewhere the cheapest model that runs each reliably).
If a skill is unavailable, say so and continue with the others.

Pass `code-review` its spec source with the fixed point: the files in
`<backlog>/items/` that the branch works (the session's items, or the item
number in the branch name) and `<specs>/<area>/spec.md` for their `area` when
it exists. When there are neither, pass "no spec: skip the Spec axis".

Handle every finding in the three reports by the first row that fits:

| Finding | Action |
| --- | --- |
| The fix would change what the feature does in a way that no written rule (below) settles | Stop |
| Reviewers contradict each other or an earlier round, or a cut goes against the project's written rules, and those rules settle it | Follow them, and report it |
| Reviewers contradict each other or an earlier round, and nothing written settles it | Stop |
| Real problem too big for this item | Log a new backlog item |
| Security finding that survived the disprove step, hard standards violation, spec gap, or wrong behaviour | Fix |
| Behaviour nobody asked for | Fix by cutting it |
| `ponytail-review` cut | Fix when the tests stay green; otherwise undo it and report it |
| Judgement-call code smell | Report in the final report only |

The **written rules** are the project's instructions, decisions and conventions,
the backlog item and its spec. They win over a cut for simplicity.

At a stop, show the finding, what each reviewer said, and the decision it
needs, then wait for the user's answer. Log a new item with
`qbs backlog new "<title>"`, filled in as `docs/agents/backlog.md`
describes, with `source:` naming this review. Commit the fixes to the branch
and rerun the repository's tests.

### Rounds

One review, full or of later commits, with its findings handled, is a **round**.
It had something to fix when handling its findings changed the branch. The
**reviewed head** is the head that the last round read, so without its fixes.

Review each round's fixes in a next round, as **Later commits** says, until a
round has nothing to fix: only then may the reviewed head merge. The third round
of a Ship that had something to fix is a stop: commit its fixes, rerun the tests,
then show what each round found and ask whether to go on. On a yes, the count
starts again. When the user says to merge as it is, the head that they were
shown counts as reviewed.

### Later commits

A clean Stay current merge on top of the reviewed head adds nothing of the
branch's own, so it needs no review. Anything else committed there, such as the
fixes of a round, a fix for a failed check, pull request feedback, or a merge
with resolved conflicts, is reviewed before the merge. Which review depends on
what the new commits touch:

- **Secrets, the user's data, permissions, dependencies, or agent instructions**
  (skills, rules, `AGENTS.md`, prompts): run the full review again.
- **Anything else**: one reviewer, in one subagent on Sonnet (in Claude Code;
  elsewhere the cheapest model that does it reliably). It reads only the new
  commits, which this prints, those of a merged branch included, without what
  staging or the default branch brought in (a Hotfix leaves
  `origin/<staging>` out of it), and the code that calls what they changed:

  ```bash
  git log -p --remerge-diff <reviewed>..HEAD --not origin/<staging> origin/<default>
  ```

  Its brief holds that command, the spec source, the repository's standards
  files, and all four questions:

  1. Standards: do they break a documented standard or the project structure?
  2. Spec: do they do what the item and its spec ask, and nothing else?
  3. Simplicity: what would `ponytail-review` cut that no written rule asks for?
  4. Security: do they open a hole that holds up against `review-security`'s
     **Checklist** and **Exclusions**, after an attempt to disprove it?

Either one is a round: handle its findings as those of the first.

## Final report

Plain and short, with no diagrams the user did not ask for. It lists:

- the pull request URL and title;
- the doc changes committed in step 1;
- the tests added;
- what the agent saw when it ran the app, and where the captures live;
- what was not judged by a person, as the pull request's
  `## Not judged by a person` lists it;
- the rounds of review, which reviews ran in each, and the findings fixed,
  reported, logged, or settled by a written rule;
- when there were no checks to wait for, that none ran, and why;
- new backlog items;
- that both `update-docs` runs happened, or which one was skipped and why;
- anything torn down: worktrees and branches removed in step 9 and by
  **Session cleanup**, and what the live test started.

## Promote

1. Resync staging (below) so it contains every commit on the default branch.
2. List the waiting features with the `git log` from Ship step 7. Stop if
   there are none. Then list the **flagged** ones, whose squash commit body
   carries `## Not judged by a person`:

   ```bash
   git log --no-merges --format='%h %s' --grep='^## Not judged by a person$' origin/<default>..origin/<staging>
   ```

   Show each with that section from `git show -s --format=%b <sha>`; it
   names what to look at and the backlog item holding any captures.

3. Audit and test staging: in the worktree from **Resync staging**, with
   `HEAD` at `origin/<staging>` and no local changes, invoke `security-audit`
   (with the Skill tool). Show its findings and ask which to fix. Accepted
   findings stay in the audit report and out of the pull request and patch
   notes. If the skill is unavailable, stop and say so.

   In the same worktree, run the repository's full test suite: every suite,
   including any its gate skips for a branch. A failure stops the promotion.

   Fixes reach staging through **Ship**, then Promote restarts, so the audit
   and the full suite cover the commit being promoted.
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
   the audit and the full suite first. When step 2 listed no flagged features, ask as before.
   Otherwise run one batched live test of staging as part of this ask, so
   the user answers once:
   - Set up the app in the worktree from step 3, with `HEAD` at
     `origin/<staging>`, as Ship step 3.1 does, its asks included.
   - Put Ship step 3.2's checklist in the merge ask, with what to try being
     every flagged feature's `## Not judged by a person` items, each
     pointing to its backlog item's captures in `<backlog>/items/assets/`.
   - Once the user answers, tear down as Ship step 3.4 says.

   When **What's new** (below) applies, the ask also shows the exact text
   that goes on the release and says that it will be public there, so the
   user can take out anything private. Before merging, put their changes in
   the file, bump its version and publish it again (Patch notes step 5).

   On approval, wait for the checks as **Wait once** says, then, once they
   pass, merge with a merge commit, which keeps each feature commit visible to
   the release tooling:

   ```bash
   gh pr merge <number> --merge
   ```

   If the repository disallows merge commits, stop and tell the user.
7. Resync staging.
8. If release-please (or similar) opens a release pull request, tell the user
   to check that each feature appears once in its changelog before merging
   it, and to resync staging after it merges.
9. When **What's new** applies, put it on the release once that is out.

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
   `<artifacts>/releases/<YYYY-MM-DD>-<staging>-to-<default>.md`,
   for people who use the project rather than its maintainers. A `# Patch notes` heading with the date, the range, and the
   page version (`v1`, bumped on each edit), then `## New`, `## Improved`,
   and `## Fixed`, leaving out empty sections. One plain-language bullet per
   change, saying what users can now do or what no longer goes wrong, ending
   with its pull request link, or its commit link when it has no pull
   request. Rewrite commit titles; never paste them. Leave out changes
   nobody outside the repository notices (tests, CI, refactors, chores).
   When **What's new** (below) applies, write that section too.
4. Show the notes and ask for changes.
5. Publish them as a Claude Artifact: this skill asks for a Markdown
   artifact, so publish the `.md` file itself. When `<artifacts>/index.md`
   already lists the file, read the live version first, keep the newer
   copy, and republish to its URL. Add or update its index line: title,
   path, "patch notes for this promotion", URL, owning account, and
   version. If the Artifact tool is unavailable, update the local file and
   its index version, and say it needs publishing from the owning account.

## What's new

Applies only when the project's release guide, `CONTRIBUTING.md` or the
document it names for releases, asks for "What's new" on each release.

**Write it** in Patch notes step 3, as the file's first section, above
`## New`, so the user sees it with the notes in step 4:

```markdown
## What's new

- One plain sentence.
```

One to three such lines, each one sentence of at most 200 characters on what
matters most to people who use the project. They are shown as plain text, so
write no links, bold or code marks, and no commit titles.

**Put it on the release** after the Promote merge. The release is the first
one that holds the merge commit, and it is out once it is no longer a draft.
Before that, its own text may still be written. Wait for it, with a 10-minute
timeout on the command:

```bash
merge=$(gh pr view <number> --json mergeCommit -q .mergeCommit.oid)
for i in $(seq 18); do
  git fetch -q origin --tags
  tag=$(git tag --contains "$merge" --sort=creatordate | head -1)
  [ -n "$tag" ] && [ "$(gh release view "$tag" --json isDraft -q .isDraft)" = false ] && break
  tag=; sleep 30
done; echo "release: ${tag:-not out}"
```

Then put the file's text, from `## What's new` to its end, above what the
release says already:

```bash
notes=<the patch notes file> old=$(mktemp) new=$(mktemp)
gh release view <tag> --json body -q .body > "$old" &&
  ! grep -q "^## What's new" "$old" && grep -q "^## What's new$" "$notes" &&
  { sed -n "/^## What's new$/,\$p" "$notes"; echo; cat "$old"; } > "$new" &&
  gh release edit <tag> --notes-file "$new"
```

Done when `gh release view <tag> --json body -q .body` begins with
`## What's new` and still ends with the text it had. When the release is not
out, such as one that waits for the user to merge a release pull request or a
failed build, tell them what it waits for, and finish this once it is out.

## Hotfix

Cut the branch from `origin/<default>`, then follow Ship with the default
branch in place of staging throughout. Besides the final review's stops, a
Hotfix stops once: before the merge into the default branch, show
the pull request URL and title and what the final review fixed, and wait
for the user's approval. That merge, and the staging step below, run in
the main conversation; then Ship goes back to the subagent for steps 7–10.

After it merges, fast-forward staging when Resync staging finds it holds
nothing of its own. Otherwise leave staging as it is, since the next
promotion brings the fix in, and say so in the final report; resync it only
if the user asks, to test with the fix or because it would conflict.

## Resync staging

Run after a promotion or a release commit lands on the default branch, and
after a hotfix as Hotfix says. Never merge the default branch into staging:
staging fast-forwards or is rebased onto it. Use the worktree where staging is
checked out (`git worktree list`), or add a temporary one, with no local
changes. A temporary one you added goes once the Promote or resync that needed
it ends, a stop included: do **Session cleanup** step 1 for it, then from the
primary checkout run `git worktree remove <path>`. Keep the local staging
branch. When `git -C <worktree> status --porcelain` is not empty, or step 1
says to keep the worktree, keep it and say why.

Bring it level with the remote, then check `git rev-parse <staging>`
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

- Ask before every merge into the default branch and every force-push.
  Ship step 6's leased delete of the merged remote branch is not a force-push.
  Never ask before a merge into staging.
- Merge into staging only when the checks pass and the head is the reviewed
  head (**Final review**, **Later commits**), or a clean Stay current merge on
  top of it.
- Never merge a Hotfix whose head neither of those reviews has covered.
- Never merge a Promote whose staging tip the security audit and the full
  test suite have not covered.
- Never merge the default branch into staging; Resync staging says how.
- Delete only this feature's qualifying worktrees and branches, its merged
  remote branch, the temporary worktree **Resync staging** added, and what
  **Session cleanup** names, without asking; ask before deleting any other.
- When the user asked for a live test, or an item is tagged `live-test`,
  push and open the pull request only after they approve it.
- Stop for the user on a conflict or failed check that the main
  conversation could not fix in two attempts, and report the state, after
  tearing down anything the live test started.
- Preserve unrelated user changes.
