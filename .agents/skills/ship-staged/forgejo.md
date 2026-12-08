# Shipping on Forgejo

The branch model and every rule in `SKILL.md` hold; only the commands that
talk to the forge change. They go through [`forgejo-api.sh`](forgejo-api.sh)
in this skill's directory, written `F` below:

```bash
F="sh <this skill's directory>/forgejo-api.sh"
$F GET /pulls/12            # paths are relative to /api/v1/repos/<owner>/<repo>
jq -n '{...}' | $F POST /pulls   # POST, PATCH, PUT read the JSON body from stdin
```

## Setup

`forgejo-api.sh` reads two things and says which one is missing:

- **The web URL**, from `git config forgejo.url`. An SSH remote's port is
  not the web port, so ask the user for it (`http://localhost:3000` for a
  Forgejo on this machine), then run `git config forgejo.url <url>`.
- **An access token**, in `~/.config/qbs/forgejo-token`. Only the user can
  make one: at `<url>/user/settings/applications`, a token with
  **repository: read and write**. Then they save it without it showing on
  screen:

  ```bash
  mkdir -p ~/.config/qbs && (umask 077; read -rsp 'Forgejo token: ' t && printf '%s\n' "$t" > ~/.config/qbs/forgejo-token)
  ```

Done when `$F GET '' | jq -r .default_branch` prints the default branch.

## Commands

| `gh` in `SKILL.md` | Forgejo |
| --- | --- |
| `gh repo view` (default branch), `gh auth status` | `$F GET '' \| jq -r .default_branch` |
| `gh pr create --base <base> --title … --body-file <body>` | `jq -n --arg head "$(git branch --show-current)" --arg base <base> --arg title "<title>" --rawfile body <body> '{head: $head, base: $base, title: $title, body: $body}' \| $F POST /pulls \| jq '{number, html_url}'` |
| `gh pr view <n> --json headRefOid` | `$F GET /pulls/<n> \| jq -r .head.sha` |
| `gh pr view <n> --json state,headRefOid` | `$F GET /pulls/<n> \| jq '{merged, sha: .head.sha}'`; `merged: true` is `MERGED` |
| `gh pr view <n> --json title,body` | `$F GET /pulls/<n> \| jq '{title, body}'` |
| `gh pr checks <n> --watch` | **Checks** below |
| Ship's `gh pr merge <n> --squash …` | `$F GET /pulls/<n> \| jq --arg sha <approved head SHA> '{Do: "squash", MergeTitleField: "\(.title) (#\(.number))", MergeMessageField: .body, head_commit_id: $sha, delete_branch_after_merge: true}' \| $F POST /pulls/<n>/merge` |
| Promote's `gh pr merge <n> --merge` | `jq -n --arg sha <audited staging SHA> '{Do: "merge", head_commit_id: $sha}' \| $F POST /pulls/<n>/merge` |

`head_commit_id` makes Forgejo refuse the merge when the pull request's head
has moved; check `.head.sha` against the approved SHA first all the same, as
Ship step 6 says. `delete_branch_after_merge` removes only the remote
branch: the local one waits for Ship step 9, then `git fetch --prune`.

## Checks

A repository whose workflows have no runner leaves its checks `pending`
forever, so the wait has a 15-minute bound:

```bash
for i in $(seq 30); do
  s=$($F GET /commits/<sha>/status | jq -r 'if .total_count == 0 then "none" else .state end')
  [ "$s" = pending ] || break
  sleep 30
done; echo "checks: $s"
```

- `none`, `success`, or `warning`: the checks pass.
- `failure` or `error`: failed checks; stop and report.
- `pending`: show `$F GET /commits/<sha>/status | jq '.statuses[] | {context, status, description}'`
  and ask the user whether to keep waiting or merge without the checks.

## Mirror to GitHub

In Preflight, when `git remote -v` lists a `github.com` URL and
`$F GET /push_mirrors` prints `[]`, offer to mirror the repository to that
GitHub repository as a read-only backup. First tell the user what it
means: Forgejo force-pushes every branch and tag to GitHub, so anything
pushed or merged on GitHub directly is overwritten (stop merging there
first), and branches deleted on Forgejo stay on GitHub. On a yes:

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
