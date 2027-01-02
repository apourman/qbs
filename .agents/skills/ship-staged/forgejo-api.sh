#!/bin/sh
# Usage: forgejo-api.sh METHOD PATH < body.json
# Calls the Forgejo API for the repository at `origin`. PATH is relative to
# /api/v1/repos/<owner>/<repo> ('' for the repository itself); a PATH that
# starts with /api/v1/ is used as is, and is the only kind that works before
# `origin` exists. POST and PATCH send stdin as the JSON body. The
# token never reaches argv or output: a failed call prints only its HTTP
# status, since Forgejo echoes a rejected token. The Forgejo that comes with qbs
# is sent it only while it runs. What Forgejo refuses for about a second only, a
# pull request right after the push and a merge that it still checks, is tried
# again for ten seconds.
set -eu

die() { echo "forgejo-api: $*" >&2; exit 1; }
# The host of an address without its port; a bracketed IPv6 host stays whole.
host() { printf '%s\n' "$1" | sed -E 's#^[a-z+]+://##; s#[/?\#].*##; s#.*@##; s#^(\[[^]]*]|[^:[]*):.*#\1#'; }

method=$1 path=$2
shift 2
url=$(git config forgejo.url) || die "no web URL; ask the user, then: git config forgejo.url <url>"
origin=$(git remote get-url origin 2>/dev/null) || origin=
h=$(host "$url")
[ -z "$origin" ] || [ "$h" = "$(host "$origin")" ] || die "forgejo.url host '$h' is not origin's host; refusing to send the token"
# As qbs does, take no user, query or fragment. Only plain characters may name the
# server, so curl cannot read a different one there than the checks do.
server=${url#*://} server=${server%%/*}
case $server in
  '' | :* | *[!][A-Za-z0-9._:-]*) server= ;;
esac
case $url in *[?#]*) server= ;; esac
[ -n "$server" ] || die "forgejo.url must be the server's plain address, such as https://git.example.com"
case $url in
  https://* | http://localhost | http://localhost[:/]* | http://127.0.0.1 | http://127.0.0.1[:/]*) ;;
  *) die "forgejo.url must start with https://, or http:// for localhost or 127.0.0.1" ;;
esac
case $path in
  /api/v1/*) ;;
  *)
    [ -n "$origin" ] || die "no origin remote; only /api/v1/ paths work without one"
    path=/api/v1/repos/$(printf '%s\n' "$origin" | sed -E 's#/*$##; s#\.git$##; s#.*[/:]([^/:]+/[^/]+)$#\1#')$path
    ;;
esac

# Any program on this computer can answer on the port of the Forgejo that comes with qbs
# while that one is off, so it gets the token only when qbs says that it runs. qbs says so
# by giving Git the key.
account=${QBS_HOME:-$HOME/.qbs}/forgejo/data/account.json
case $server in
  localhost:* | 127.0.0.1:*)
    if [ -f "$account" ]; then
      port=$(sed -n 's/.*"port":\([0-9][0-9]*\).*/\1/p' "$account")
      [ -n "$port" ] || die "cannot read $account, which names the port of the Forgejo that comes with qbs"
      if [ "${server#*:}" -eq "$port" ] 2>/dev/null; then
        printf 'protocol=http\nhost=127.0.0.1:%s\n\n' "$port" | qbs git-credential get | grep -q '^password=' ||
          die "the Forgejo that comes with qbs is not running, or qbs is not on PATH, so it is not sent the token; start qbs"
      fi
    fi
    ;;
esac

# ponytail: one token for every Forgejo; key the file by host when a second server appears.
token_file=$HOME/.config/qbs/forgejo-token
[ -s "$token_file" ] || die "no token in $token_file; see forgejo.md Setup"
# Windows keeps no such permissions, and Git's ls shows every file there as readable by all:
# as qbs does, leave the token to the user's own folder.
case $(uname -s) in
  MINGW* | MSYS*) ;;
  *)
    case $(ls -l "$token_file") in
      -r[w-]-------*) ;;
      *) die "$token_file is readable by others; run: chmod 600 $token_file" ;;
    esac
    ;;
esac

headers=$(mktemp)
trap 'rm -f "$headers"' EXIT
printf 'Authorization: token %s\nContent-Type: application/json\n' "$(cat "$token_file")" > "$headers"

body=
case $method in POST | PATCH) body=$(cat); set -- --data-binary @- ;; esac
# As qbs does, reach a localhost Forgejo at 127.0.0.1 only, and through no proxy.
case $url in
  http://*) set -- "$@" --noproxy localhost,127.0.0.1 --connect-to localhost::127.0.0.1: ;;
esac
nl='
'
tries=10
while :; do
  # -g: curl takes brackets and braces as written, not as a range of addresses.
  answer=$(printf '%s' "$body" | curl -sS -g -L -X "$method" -H @"$headers" -w '\n%{http_code}' "$@" "${url%/}$path")
  code=${answer##*"$nl"} answer=${answer%"$nl"*} tries=$((tries - 1))
  [ "$code" -ge 400 ] || break
  # A merge is refused with 405 for good reasons too, which stay.
  case "$method $path $code $answer" in
    'POST '*'/pulls 404 '* | 'POST '*'/merge 405 '*'try again later'*) [ "$tries" = 0 ] || { sleep 1; continue; } ;;
  esac
  die "the server returned error: $code"
done
printf '%s' "$answer"
