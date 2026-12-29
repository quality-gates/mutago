#!/usr/bin/env bash
set -euo pipefail

expected="$(awk '$1 == "go" { print $2; exit }' go.mod)"
actual="$(GOTOOLCHAIN=local go env GOVERSION)"

if [[ "$actual" != "go$expected" ]]; then
  printf 'selected Go toolchain %s does not match go.mod version go%s\n' "$actual" "$expected" >&2
  exit 1
fi

printf 'selected Go toolchain %s matches go.mod version go%s\n' "$actual" "$expected"
