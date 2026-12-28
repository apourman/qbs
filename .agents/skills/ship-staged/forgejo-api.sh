#!/bin/sh
# Usage: forgejo-api.sh METHOD PATH < body.json
# Calls the Forgejo API for the repository at `origin`. PATH is relative to
# /api/v1/repos/<owner>/<repo> ('' for the repository itself); a PATH that
# starts with /api/v1/ is used as is, and is the only kind that works before
# `origin` exists. POST sends stdin as the JSON body. The token never reaches
# argv or output: a failed call prints only its HTTP status, since Forgejo
# echoes a rejected token.
set -eu

die() { echo "forgejo-api: $*" >&2; exit 1; }
host() { printf '%s\n' "$1" | sed -E 's#^[a-z+]+://##; s#[/?\#].*##; s#.*@##; s#:.*##'; }

method=$1 path=$2
shift 2
url=$(git config forgejo.url) || die "no web URL; ask the user, then: git config forgejo.url <url>"
origin=$(git remote get-url origin 2>/dev/null) || origin=
h=$(host "$url")
[ -z "$origin" ] || [ "$h" = "$(host "$origin")" ] || die "forgejo.url host '$h' is not origin's host; refusing to send the token"
case $h:$url in
  localhost:* | 127.0.0.1:* | *:https://*) ;;
  *) die "forgejo.url must use https unless the server is this machine" ;;
esac
case $path in
  /api/v1/*) ;;
  *)
    [ -n "$origin" ] || die "no origin remote; only /api/v1/ paths work without one"
    path=/api/v1/repos/$(printf '%s\n' "$origin" | sed -E 's#/*$##; s#\.git$##; s#.*[/:]([^/:]+/[^/]+)$#\1#')$path
    ;;
esac

# ponytail: one token for every Forgejo; key the file by host when a second server appears.
token_file=$HOME/.config/qbs/forgejo-token
[ -s "$token_file" ] || die "no token in $token_file; see forgejo.md Setup"
case $(ls -l "$token_file") in
  -r[w-]-------*) ;;
  *) die "$token_file is readable by others; run: chmod 600 $token_file" ;;
esac

headers=$(mktemp)
trap 'rm -f "$headers"' EXIT
printf 'Authorization: token %s\nContent-Type: application/json\n' "$(cat "$token_file")" > "$headers"

[ "$method" = POST ] && set -- --data-binary @-
# As qbs does, reach a localhost Forgejo at 127.0.0.1 only, and through no proxy.
case $url in
  http://*) set -- "$@" --noproxy localhost,127.0.0.1 --connect-to localhost::127.0.0.1: ;;
esac
curl -sS --fail -L -X "$method" -H @"$headers" "$@" "${url%/}$path"
