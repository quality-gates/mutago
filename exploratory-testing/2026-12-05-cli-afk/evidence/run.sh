#!/bin/sh
# replay: -count=0 makes every mutant escape
cd "$(dirname "$0")"
GOMAXPROCS=1 ./mutago --workers=1 --exec-timeout=20 --test-flags=-count=0 --quiet ./...
echo "exit:$?"
