#!/usr/bin/env bash
export D="$(pwd)" GOMAXPROCS=1 GOTOOLCHAIN=go1.26.12 GOFLAGS=-buildvcs=false
set -eu
(cd port-release; go build -o "$D/port-base" ./cmd/go-mutesting)
(cd port; go build -o "$D/port-new" ./cmd/go-mutesting)
python3 check-layout.py port-new port-base
python3 confirm.py port-base port-new base-cli candidate-cli
python3 blacklist.py port-base port-new
echo PORT_OK
python3 edge.py base-cli candidate-cli port-base port-new
echo EDGE_OK
