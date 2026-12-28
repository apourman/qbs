#!/bin/sh
# Builds the Windows window for one processor, amd64 or arm64, without a C compiler:
#   tools/build-window.sh <arch> <output>
set -eu
arch=$1
mkdir -p "$(dirname "$2")"
out=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")
cd "$(dirname "$0")/../window"
# The icon, the manifest and the words in the file's properties. Go links them in by itself.
(cd cmd/qbs-window && GOOS='' GOARCH='' go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --arch "$arch" --out rsrc)
CGO_ENABLED=0 GOOS=windows GOARCH=$arch go build -trimpath -tags production -ldflags '-s -w -H windowsgui' -o "$out" ./cmd/qbs-window
