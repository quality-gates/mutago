set -eu
export D=$PWD
printf '{"Replace":{"%s/work/internal/engine/uneven_test.go":"%s/uneven.go"}}\n' "$PWD" "$PWD" >uneven.json
cd work; go test -overlay="$D/uneven.json" ./internal/engine -run '^TestUnequalRuns$' -count=1
echo UNEVEN_OK
