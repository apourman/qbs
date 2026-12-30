#!/bin/sh
# Bundles the editor of the notes pages, tools/editor/editor.js with CodeMirror, into the page.
# The bundle is committed, so only whoever changes it needs Node: see docs/adr/0003-notes-editor.md.
set -eu
cd "$(dirname "$0")/editor"
npm ci --ignore-scripts --no-audit --no-fund
# The first line says what the bundle was made from, which editor_test.go compares.
made=$(cat editor.js package-lock.json | tr -d '\r' | sha256sum | cut -d' ' -f1)
npx --no-install esbuild editor.js --bundle --minify --format=esm --target=es2022 --legal-comments=none \
  --banner:js="// CodeMirror, MIT licence: see THIRD_PARTY_NOTICES.md. Made by tools/build-editor.sh from $made" \
  --outfile=../../app/overview/presentation/codemirror.js
