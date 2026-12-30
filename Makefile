SHELL := /bin/sh

VERSION_FILE ?= VERSION
VERSION ?= $(shell tr -d '[:space:]' < "$(VERSION_FILE)" 2>/dev/null || printf '%s' dev)
DIST_DIR ?= dist
PICTURE := .agents/skills/3d-asset-pipeline/scripts/picture.py
COMPARE := .agents/skills/3d-asset-pipeline/scripts/compare.py

.PHONY: test build window install update-local enable-local-updates release release-artifacts smoke-release check-release-version clean

test:
	sh tools/check-structure.sh
	sh tools/check-readmes.sh
	go test -timeout 30m $(GOTESTFLAGS) ./...
	cd app/windows && go test $(GOTESTFLAGS) ./... && GOOS=windows go vet -tags production ./...
	python3 .agents/skills/reddit-research/scripts/test_reddit.py
	python3 .agents/skills/backlog-dispatch/scripts/test_dispatch.py
	python3 .agents/skills/backlog-dispatch/scripts/test_restart.py
	if python3 -c 'import numpy' 2>/dev/null; then python3 $(PICTURE); else uv run --no-project --with numpy $(PICTURE); fi
	if python3 -c 'import numpy, OpenImageIO' 2>/dev/null; then python3 $(COMPARE); else uv run --no-project --with numpy --with openimageio $(COMPARE); fi

build:
	go build -ldflags "-X main.version=$(VERSION)" -o bin/qbs ./cli/cmd/qbs

# The Windows window, a qbs to run beside it, and its test, which runs on Windows: see
# app/windows/README.md.
window:
	tools/build-window.sh amd64 bin/qbs-window.exe
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-X main.version=$(VERSION)" -o bin/qbs.exe ./cli/cmd/qbs
	cd app/windows && CGO_ENABLED=0 GOOS=windows go test -c -tags production -o ../../bin/window-test.exe ./tests/cmd/qbs-window

PREFIX ?= /usr/local

install: build
	mkdir -p "$(PREFIX)/bin"
	cp -f bin/qbs "$(PREFIX)/bin/qbs"
	chmod 755 "$(PREFIX)/bin/qbs"

update-local:
	PREFIX="$(HOME)/.local" ./tools/update-local.sh

enable-local-updates:
	git_dir="$$(git rev-parse --git-path hooks)"; mkdir -p "$$git_dir"; cp tools/post-commit-local "$$git_dir/post-commit"; chmod 755 "$$git_dir/post-commit"

release:
	./tools/release.sh

release-artifacts:
	VERSION=$(VERSION) DIST_DIR=$(DIST_DIR) ./tools/build-release.sh

check-release-version:
	./tools/check-release-version.sh $(VERSION)

smoke-release: release-artifacts
	VERSION=$(VERSION) QBS_RELEASE_DIR=$(DIST_DIR) ./tools/smoke-release.sh

clean:
	rm -rf $(DIST_DIR) bin
