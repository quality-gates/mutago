# Wide block discovery: Mutago #347

Compared `ef793c6` with the tree in [candidate-tree.txt](candidate-tree.txt). Apple M3, macOS arm64, Go 1.26.12. A busy shared machine: see ranges and raw samples, not absolute latency predictions. Values below are medians (min–max) of five alternating pairs, changing which binary went first each pair. No timing claim for running the tests of a mutated program.

## End to end: seconds, lower is better

`--no-exec --workers=1 --exec-timeout=120`, `GOMAXPROCS=1`, warmed by a separate run that preserves files and checks the count and SHA-256 of their names and contents. Timed runs include package loading, writes, and normal cleanup. Both binaries ran against the same fixtures and the same clean baseline tree. Zero command failures. [All times and hashes](candidate-cli.json).

| Fixture | Files per side | Before | After | Change |
|---|---:|---:|---:|---:|
| spaces-800 | 800 | 23.172 (17.454–24.357) | 1.253 (0.716–2.673) | -94.6% |
| mixed-800 | 800 | 14.868 (13.893–16.516) | 0.719 (0.626–0.824) | -95.2% |
| repeated-800 | 800 | 7.626 (6.142–11.919) | 0.566 (0.479–0.951) | -92.6% |
| tabs-800 | 800 | 4.479 (4.033–4.712) | 0.659 (0.443–1.465) | -85.3% |
| tree | 6225 | 6.619 (6.135–7.554) | 6.330 (6.030–7.448) | -4.4% |

The fixtures use `statement/remove`. Spaces uses two spaces for the outer block and four for its body. Mixed indentation alternates spaces and tabs and ends with spaces. Repeated uses the same layout and repeats three operands. Tabs is gofmt-formatted. Tree uses all mutators on Mutago itself. Treat differences with overlapping ranges as inconclusive.

## Isolated stable ID discovery

`BenchmarkWideBlockIdentities` checks the number of stable IDs. Time includes the walk, printing, diff, occurrence accounting and hashing. Memory is cumulative decimal MB per discovery, not resident or peak. [All samples](bench.txt).

| Fixture | Before, ms | Before, MB | After, ms | After, MB |
|---|---:|---:|---:|---:|
| mixed/800 | 5112.2 (4213.0–20055.9) | 4573.74 | 301.6 (226.4–413.1) | 209.13 |
| repeated/100 | 25.1 (14.3–36.6) | 14.46 | 3.7 (2.3–6.6) | 3.37 |
| repeated/200 | 153.0 (141.9–190.4) | 94.04 | 16.9 (10.3–20.1) | 13.28 |
| repeated/400 | 1690.2 (877.2–4312.9) | 642.84 | 67.7 (54.0–76.5) | 52.86 |
| repeated/800 | 7056.0 (3395.5–21444.7) | 4535.11 | 247.4 (240.0–499.8) | 210.31 |
| spaces/100 | 24.4 (14.3–28.6) | 16.08 | 4.1 (2.3–7.3) | 2.95 |
| spaces/200 | 144.4 (118.4–316.6) | 101.00 | 18.2 (14.2–25.1) | 11.97 |
| spaces/400 | 1374.2 (693.2–1870.6) | 675.00 | 53.3 (42.1–72.1) | 48.16 |
| spaces/800 | 5331.2 (3338.3–12608.6) | 4679.28 | 277.2 (205.0–390.2) | 209.46 |

## Why the change helps

Each diff compares only lines that occur on both sides. For projections of lengths p ≤ q, let d be p minus their longest common subsequence length. The matcher scans in O((p+q)(d+1)) time and stores O(p(d+1)) starts in addition to the linear projections. Traceback uses original lines, not the projected order, to preserve deletion-first ties. Disjoint changes need no table. Many reordered shared lines can still require quadratic work per diff. The benchmark is not a universal bound.

Space-indented blocks used to cause a full matrix per candidate. Removing that left printing as a major cost: a separate [component run](bounds.txt) took about 518 ms to print 800 whole blocks to a discard writer, versus about 130 ms just to write 800 files and about 23 GB/s copying 64 MiB. These are noisy measurements of components, not additive or strict hardware limits. Consecutive, single-line statements now share a single rendering of the original block; the printer still renders the changed assignment. Other layouts and empty replacements use normal whole-node capture. The output itself still has quadratic byte volume across this family of fixtures, as do retained full replacement keys when IDs are needed.

## What still costs time

In five separate runs of the candidate on the spaces fixture, `os.WriteFile` accounted for 600 of 920 ms (65%) of sampled process CPU. Opening files accounted for half of that. The CLI must still create, write and delete 800 files (7,646,508 bytes of generated source). [CPU by call path](cli-cum.txt) and [flat CPU](cli-top.txt). These profiles exclude child processes and are not wall-time breakdowns.

A separate 10-iteration [ID CPU profile](id-cpu.txt) shows runtime memory management, formatting and hashing. `baseline.MutantIDAt` and its callees account for 51% of [sampled allocations](id-mem.txt). That path still runs for execution and selection, not for unselected generation. It would be the next place to consider reducing copies without changing ID semantics.

## Verification

[Repository checks and CLI probes](checks.txt) · [Model results](models.md). The changed-line mutation gate does not target the engine. The differential tests, ordered digests and CLI comparisons check compatibility directly. [Additional LF and CRLF layout probes](check-layout.py) exercise a function literal, a selector, a composite literal, a comment and an empty replacement.

## Reproduce

Use a clean baseline checkout at `quality-gates/mutago` and a scratch directory at `.audit/check` beside `quality-gates`. Place these scripts and `base-cli` and `candidate-cli` builds of `./cmd/mutago` there. Export `D` as the absolute scratch path, `GOMAXPROCS=1`, `GOTOOLCHAIN=go1.26.12` and `GOFLAGS=-buildvcs=false`. Give both builds the same warm Go cache.

```sh
python3 "$D/measure.py" base-cli candidate-cli --cases spaces-800,mixed-800,repeated-800,tabs-800,tree --output candidate-cli.json
```

For isolated timings use the new `internal/engine/mutantid_bench_test.go` in both trees. For parity, add the attached `bounds_test.go` temporarily to `internal/engine` in each disposable checkout (or use a Go overlay). Set `side` to `basebound` or `candidate` in the corresponding checkout:

```sh
go test -c -o "$D/$side.test" ./internal/engine
"$D/$side.test" -test.run '^$' -test.bench '^BenchmarkWideBlockIdentities$' -test.benchtime=1x
"$D/$side.test" -test.run '^TestBoundParity$' > "$D/$side.parity"
```

Repeat the timing command in alternating order. `python3 "$D/selection.py"` compares the two parity files and materializes the selected IDs with both CLIs. [Selection and ordered ID, checksum and source digests](selected.json). [Iteration log](decision.tsv).
