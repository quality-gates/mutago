#!/usr/bin/env bash
export D="$(pwd)" GOMAXPROCS=1 GOTOOLCHAIN=go1.26.12 GOFLAGS=-buildvcs=false
set -euo pipefail
export BLOCK=800
python3 literals.py released work
(cd released; go build -o "$D/base-cli" ./cmd/mutago)
(cd work; go build -o "$D/candidate-cli" ./cmd/mutago)
python3 real.py base-cli candidate-cli --cases spaces-800,mixed-800,repeated-800,tabs-800,tree --output fullcli.json >fullcli.log
python3 long.py oldx released newx work
for b in oldx newx; do
 ./$b.t -test.run ^TestBoundParity > $b.parity; cat $b.parity
 for n in 100 200 400 800; do BLOCK=$n MODE=live ./$b.t -test.run ^TestPhysics; done
 for s in tabs repeated mixed same empty unflat; do STYLE=$s MODE=live ./$b.t -test.run ^TestPhysics; done
 ./$b.t -test.run '^$' -test.bench '^BenchmarkWideBlockIdentities$' -test.benchtime=3x -test.benchmem
done
cmp oldx.parity newx.parity
python3 seven.py
python3 check-layout.py base-cli candidate-cli
python3 pairs.py serial newx hash:8,copy:18,print:25
python3 pairs.py measured oldx,newx ids:4,ids:3:mixed,ids:3:repeated,ids:6:tabs,ids:6:same,ids:1:unflat,ids:1:empty,walk:15,checksums:8,reverse:10::800,reverse:2::3200,dense:8::800,dense:2::3200,interleaved:4::3200,interleaved:2::6400,near:10::3200,near:4::12800,near:1::100000,rotate:3::12800,rotate:1::99968,sparsemove:1,boundary:1,skew:1,skewrev:1,io:1,emit:1
for b in oldx newx; do
 n=150; if test "$b" = oldx;then n=10;fi
 ./$b.t -test.run '^$' -test.bench '^BenchmarkWideBlockIdentities$/^spaces$/^800$' -test.benchtime=${n}x -test.cpuprofile $b.cpu -test.memprofile $b.mem
 go tool pprof -top -nodecount=14 $b.t $b.cpu >$b.cpu.txt
 go tool pprof -top -nodecount=14 $b.t $b.mem >$b.mem.txt
done
./newx.t -test.run '^$' -test.bench '^BenchmarkChangedLinesNearReorder$' -test.benchtime=5x -test.benchmem
python3 fuzz.py
bash uneven.sh
python3 loader.py
python3 blacklist.py base-cli candidate-cli
echo FINAL_OK
