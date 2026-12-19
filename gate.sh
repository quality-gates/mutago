#!/bin/sh
set -eu
docker run --rm --cpus=2 --memory=2g "$1" sh -ec '
  test ! -e .git
  test "$(git config --global --get safe.directory)" = /workspace
  go version
  for c in bash git curl python3 java shasum gcc gocyclo ineffassign messgo mutago; do command -v "$c"; done
  go mod verify
  go build ./...
  make lint
  make test ./internal/parser ./internal/importing
  python3 -B -m unittest discover -s scripts
  ./.agents/skills/verify-custom-exec-restore/check.sh
  ./scripts/ci/toolchain-compat.sh
'
