#!/bin/sh
set -eu
: "${REPO:?Set REPO to the path of the Mutago checkout}"
base=75139453646555aceb07d139e941a53be941bdbd
evidence=$PWD
tmp=$(mktemp -d)
trap 'rm -r "$tmp"' EXIT
git clone -q --no-checkout --local "$REPO" "$tmp/repo"
git -C "$tmp/repo" archive "$base" > cold-base.tar
git -C "$tmp/repo" read-tree "$base"
git -C "$tmp/repo" apply --cached "$evidence/combined.patch" "$evidence/docs.patch"
lean=$(git -C "$tmp/repo" write-tree)
test "$lean" = 679191e1c5c042939cd256aa0e3052b8bc5fc73e
git -C "$tmp/repo" archive "$lean" > cold-final.tar
git -C "$tmp/repo" apply --cached "$evidence/deps.patch"
candidate=$(git -C "$tmp/repo" write-tree)
test "$candidate" = 60da2634357838ae890dda579d5fb8482fc9bfd9
git -C "$tmp/repo" archive "$candidate" > cold-deps.tar
