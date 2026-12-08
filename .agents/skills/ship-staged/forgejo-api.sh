#!/bin/sh
# Usage: forgejo-api.sh METHOD PATH < body.json
# Calls the Forgejo API for the repository at `origin`. PATH is relative to
# /api/v1/repos/<owner>/<repo> ('' for the repository itself). POST, PATCH,
# and PUT send stdin as the JSON body. The token never reaches argv or output.
set -eu

url=$(git config forgejo.url) || {
  echo "forgejo-api: no web URL; ask the user, then: git config forgejo.url <url>" >&2
  exit 1
}
# ponytail: one token for every Forgejo; key the file by host when a second server appears.
token_file=$HOME/.config/qbs/forgejo-token
[ -s "$token_file" ] || {
  echo "forgejo-api: no token in $token_file; see forgejo.md Setup" >&2
  exit 1
}
repo=$(git remote get-url origin | sed -E 's#/*$##; s#\.git$##; s#.*[/:]([^/:]+/[^/]+)$#\1#')

headers=$(mktemp)
trap 'rm -f "$headers"' EXIT
printf 'Authorization: token %s\nContent-Type: application/json\n' "$(cat "$token_file")" > "$headers"

case $1 in
  POST | PATCH | PUT) set -- "$1" "$2" --data-binary @- ;;
esac
method=$1 path=$2
shift 2
curl -sS --fail-with-body -X "$method" -H @"$headers" "$@" "${url%/}/api/v1/repos/$repo$path"
