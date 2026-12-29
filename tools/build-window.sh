#!/bin/sh
# Builds the Windows window for one processor, amd64 or arm64, without a C compiler:
#   tools/build-window.sh <arch> <output> [version]
# The release names its version, which the file's properties then show.
set -eu
arch=$1
version=${3-}
mkdir -p "$(dirname "$2")"
out=$(readlink -f "$2")
cd "$(dirname "$0")/../app/windows"
# The icon, the manifest and the words in the file's properties. Go links them in by itself.
(cd cmd/qbs-window && GOOS='' GOARCH='' go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --arch "$arch" --out rsrc ${version:+--file-version "$version" --product-version "$version"})
CGO_ENABLED=0 GOOS=windows GOARCH=$arch go build -trimpath -tags production -ldflags '-s -w -H windowsgui' -o "$out" ./cmd/qbs-window
