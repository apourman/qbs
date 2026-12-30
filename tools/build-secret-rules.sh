#!/bin/sh
# Makes core/notes/data/secrets.json, by which qbs tells keys and passwords in notes, from the
# rules of gitleaks. Raise the version here, run this, and commit what it makes. It needs curl
# and Python 3.11 or later.
set -eu
version=v8.30.1
cd "$(dirname "$0")/.."
curl -sf "https://raw.githubusercontent.com/gitleaks/gitleaks/$version/config/gitleaks.toml" |
  python3 -I -c '
import json, sys, tomllib

rules = tomllib.loads(sys.stdin.read())
def but(allow):
    # One that also goes by the path would let a file through for its name alone.
    if allow.get("condition") == "AND" or not allow.keys() & {"regexes", "stopwords"}:
        return None
    return {"of": allow.get("regexTarget", "secret"), "match": allow.get("regexes", []), "has": allow.get("stopwords", [])}
def buts(allows):
    return [b for b in map(but, allows) if b]
common = but(rules["allowlist"])
# As gitleaks has it, this lets through whatever has "false" in it.
common["match"] = ["(?i)^(?:true|false|null)$" if r == "(?i)^true|false|null$" else r for r in common["match"]]
json.dump({
    "from": "gitleaks '"$version"'",
    "never": [common],
    "rules": [{
        "id": r["id"], "match": r["regex"], "near": [k.lower() for k in r["keywords"]],
        "group": r.get("secretGroup", 0), "entropy": r.get("entropy", 0), "never": buts(r.get("allowlists", [])),
    } for r in rules["rules"] if "regex" in r],
}, sys.stdout, indent=1, sort_keys=True)
print()
' >core/notes/data/secrets.json.new
mv core/notes/data/secrets.json.new core/notes/data/secrets.json
