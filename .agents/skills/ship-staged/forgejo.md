# Shipping on Forgejo

The branch model and every rule in `SKILL.md` hold; only the commands that
talk to the forge change. They go through [`forgejo-api.sh`](forgejo-api.sh)
in this skill's directory, written `F` below:

```bash
F="sh <this skill's directory>/forgejo-api.sh"
$F GET /pulls/12                 # paths are relative to /api/v1/repos/<owner>/<repo>
jq -n '{...}' | $F POST /pulls   # POST and PATCH read the JSON body from stdin
$F GET /api/v1/version           # a path under /api/v1/ is used as is, even with no origin yet
```

A failed call prints only its status (`returned error: 401`), since Forgejo
echoes a rejected token: 401 is the token (Setup), 404 the URL or repository. A
refused merge (405, 409) means the head moved, the pull request cannot merge, or
the repository disallows that merge style. Two refusals pass within about a
second, a pull request right after the push (404) and a merge that Forgejo still
checks (405). The script tries those again itself for ten seconds, so what it
prints has outlasted that. For a refused merge, read
`$F GET /pulls/<n> | jq '{mergeable, sha: .head.sha}'` and
`$F GET '' | jq '{allow_squash_merge, allow_merge_commits}'` to tell which.

## A remote at `http://localhost`

`localhost` also stands for `::1`, where another user of this computer can
listen and be sent the password, and Git tries it first. So when
`git remote -v` shows an `http://` URL whose host is `localhost`, run this for
its port (80 when it names none) before anything fetches, pulls or pushes,
Preflight's `git fetch` included:

```bash
git config --replace-all http.curloptResolve localhost:<port>:127.0.0.1 '^localhost:<port>:'
git config http.http://localhost:<port>/.proxy ''   # a proxy would look the name up itself
```

Git older than 2.37 (`git version`) ignores the first setting without a word.
There, ask the user before any fetch whether to use SSH or 127.0.0.1 (Git then
asks for the password again). For 127.0.0.1, put it in place of `localhost` in
the remote URL (`git remote set-url`, plus `set-url --push` for a separate push
URL) and run the proxy line with 127.0.0.1 too. When the remote is `origin`,
put 127.0.0.1 in `git config forgejo.url <url>` as well, since the script wants
the same host in both.

Submodules don't read the two settings above, and Git LFS ignores
`http.curloptResolve`. So in a repository with submodules (`.gitmodules`) or
Git LFS (`filter=lfs` in `.gitattributes`), where `git remote -v`,
`git config forgejo.url`, `.gitmodules` or `.lfsconfig` shows an
`http://localhost` URL, ask the user, before any fetch, to let you set these for
all their repositories as well (with no port in the URL, leave `:<port>` out):

```bash
git config --global --add url.http://127.0.0.1:<port>/.insteadOf http://localhost:<port>/
git config --global http.http://127.0.0.1:<port>/.proxy ''
git config --global lfs.transfer.enablehrefrewrite true   # rewrites the LFS links the server sends too
```

`insteadOf` matches the start of a URL letter for letter, so for one written
another way, such as `http://name@localhost:<port>/`, add a line with its start
too. Settings already there need no second ask. If they say no, stop before any
fetch and tell them why. Once set, Git asks for the password again, for
127.0.0.1; when `origin` was one of the `localhost` URLs, put 127.0.0.1 in
`git config forgejo.url <url>` too.

## Setup

`forgejo-api.sh` reads two things and says which one is missing or unsafe:

- **The web URL**, from `git config forgejo.url`. An SSH remote's port is
  not the web port, so ask the user for it (`http://localhost:3000` for a
  Forgejo on this machine), then run `git config forgejo.url <url>`. The
  script reaches an `http://localhost` address at 127.0.0.1 only, so Forgejo
  has to listen there.
- **An access token**, in `~/.config/qbs/forgejo-token`. Only the user can
  make one: at
  `<url>/user/settings/applications`, a token with **repository: read and
  write** and **user: read and write**. Shipping needs only the repository
  scope; `new-project` needs the user scope to create repositories. Then they
  save it without it showing on screen:

  ```bash
  mkdir -p ~/.config/qbs && (umask 077; read -rsp 'Forgejo token: ' t && printf '%s\n' "$t" > ~/.config/qbs/forgejo-token)
  ```

Done when `$F GET '' | jq -r .default_branch` prints the default branch.

## Commands

| `gh` in `SKILL.md` | Forgejo |
| --- | --- |
| `gh repo view` (default branch), `gh auth status` | `$F GET '' \| jq -r .default_branch` |
| `gh pr create --base <base> …` | `jq -n --arg head <head> --arg base <base> --arg title "<title>" --rawfile body <body> '{head: $head, base: $base, title: $title, body: $body}' \| $F POST /pulls \| jq '{number, html_url}'`, where `<head>` is the current branch, or staging for a Promote |
| `gh pr view <n> --json …` | `$F GET /pulls/<n> \| jq '{title, body, merged, sha: .head.sha}'`; `merged: true` is `MERGED`, `sha` is `headRefOid` |
| `gh pr list --head <branch> --state all …` | `$F GET /pulls/<staging>/<branch> \| jq '{number, state, merged}'`; 404 means it has none |
| `gh pr checks <n> --watch` | **Checks** below |
| Ship's `gh pr merge <n> --squash …` | `$F GET /pulls/<n> \| jq --arg sha <head that passed Ship step 6> '{Do: "squash", MergeTitleField: "\(.title) (#\(.number))", MergeMessageField: .body, head_commit_id: $sha, delete_branch_after_merge: true}' \| $F POST /pulls/<n>/merge` |
| Promote's `gh pr merge <n> --merge` | `jq -n --arg sha <audited staging SHA> '{Do: "merge", head_commit_id: $sha, delete_branch_after_merge: false}' \| $F POST /pulls/<n>/merge` |
| `gh pr view <n> --json mergeCommit …` | `$F GET /pulls/<n> \| jq -r .merge_commit_sha` |
| `gh release view <tag> --json isDraft …` | `$F GET /releases/tags/<tag> \| jq .draft`; 404 means it has none yet |
| `gh release view <tag> --json body …` | `json=$($F GET /releases/tags/<tag>) && printf '%s\n' "$json" \| jq -r .body`, so a failed call stops the edit |
| `gh release edit <tag> --notes-file <file>` | `id=$($F GET /releases/tags/<tag> \| jq .id) && jq -n --rawfile body <file> '{body: $body}' \| $F PATCH "/releases/$id" \| jq -r .html_url` |

`head_commit_id` makes Forgejo refuse a merge whose head moved, on top of
Ship step 6's check. Always set `delete_branch_after_merge`: left out, it
falls back to the repository's default, which on a Promote could delete
staging. On a Ship it removes only the remote branch, in place of step 6's own
delete: the local one waits for Session cleanup, then `git fetch --prune`.

## Checks

Workflows with no runner leave checks `pending` forever, so the wait stops
after 9 minutes (give the command a 10-minute timeout). A subagent in Claude
Code runs it with `seq 5` instead, up to four times while it prints `pending`
(`SKILL.md`, **Wait once**), and reads only the last result by the list below:

```bash
wf=$(git ls-tree -d --name-only <sha> .forgejo/workflows .gitea/workflows .github/workflows)
actions=$($F GET '' | jq .has_actions)
for i in $(seq 18); do
  s=$($F GET /commits/<sha>/status | jq -r --arg wf "$wf" --arg actions "$actions" \
    'if .total_count > 0 then .state elif $actions == "false" then "off" elif $wf == "" then "none" else "pending" end')
  [ "$s" = pending ] || break
  sleep 30
done; echo "checks: $s"
```

- `success`, `warning`, or `none` (the commit has no workflows): the checks
  pass.
- `off`: Actions are off for this repository, so no check will come. Go on as
  when they pass, and say in the final report that none ran, and why.
- `pending`: CI has not finished, or has no runner. Stop and report
  `$F GET /commits/<sha>/status | jq '.statuses[] | {context, status, description}'`;
  the user decides whether to wait longer or merge without the checks.
- Anything else, empty included (`failure`, `error`, a failed call): the
  checks failed; stop and report.

## Mirror to GitHub

In Preflight, when `git remote -v` lists a `github.com` URL,
`git config forgejo.mirror` is unset, and `$F GET /push_mirrors` prints
`[]`, offer to mirror the repository to that GitHub repository as a
read-only backup. First tell the user what it means: Forgejo force-pushes
every branch and tag to GitHub, so anything pushed or merged on GitHub
directly is overwritten (stop merging there first), and branches deleted on
Forgejo stay on GitHub. On a no, run `git config forgejo.mirror no`. On a
yes:

1. Use the `wizard` skill for the token, so it never passes through you.
   The user makes a fine-grained GitHub token for that one repository with
   **Contents: read and write**, plus **Workflows: read and write** when the
   repository has `.github/workflows/`. The wizard reads it as a hidden
   secret into `MIRROR_TOKEN` and runs, from the repository:

   ```bash
   MIRROR_TOKEN="$MIRROR_TOKEN" jq -n --arg url https://github.com/<owner>/<repo>.git \
     '{remote_address: $url, remote_username: "x-access-token", remote_password: env.MIRROR_TOKEN,
       sync_on_commit: true, interval: "8h0m0s", branch_filter: "*"}' | $F POST /push_mirrors
   ```

   `branch_filter: "*"` pushes branches and tags but not Forgejo's
   `refs/pull/*`, which GitHub refuses.
2. Push once and verify: `$F POST /push_mirrors-sync < /dev/null`, then
   compare `git ls-remote <github remote> <default> <staging>` with
   `git ls-remote origin <default> <staging>`. They can take a minute to
   match; if they still differ, report
   `$F GET /push_mirrors | jq '.[] | {remote_address, last_update, last_error}'`.

Done when both remotes list the same SHAs.
