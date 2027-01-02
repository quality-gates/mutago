# quality-gates/mutago: wide statement removal

Base `da105b3a630bd76fded7394f36eac83026661852` (v2.10.48); tested tree `ceea29da7ebf82af984fd59a34be7728873078a7`. The candidate changes the engine and prepares v2.10.49. [Checks](checks.txt) · [Model scope](model-check.txt) · [Selection fingerprints](seven.json) · [Verification screenshot](verification.png)

The seven wide fixtures cover spaces, mixed indentation, tabs, repeated mixed indentation, identical statements, a blank gap and empty no-ops. The two Mutago builds matched on 5,600 ordered edits, including IDs, checksums and source. All four CLIs matched on dry counts, full filenames and bytes, selected files, duplicate selection and blacklist suppression. Both LF and CRLF controls passed. Filtered form-feed literals retain the released distinction between a single whole-node print and a multi-edit splice. The unfiltered ID misses that filtered edit (exit 3), just as it did in the release. Ordinary duplicates remain selectable by occurrence.

## Single-worker measurements

Apple M3, Go 1.26.12, `GOMAXPROCS=1`. Five alternating pairs after warm-up, `--workers=1 --exec-timeout=120`. Timings below are medians. CPU = user plus system, not elapsed time. Engine measurements exclude fixture construction, parsing and type checking. CLI timing includes package loading and, except in selected runs, cleanup. The host was busy: see the [raw samples](measurements/) for ranges, allocations and CPU profiles. `oldx` is v2.10.48; `newx` is the candidate. The [decision log](decision.tsv) covers 22 experiments (18 kept, 3 refined, 1 reverted); its intermediate comparisons are not the release comparison.

For 800 space-indented statements, discovery uses **177.460 → 10.248 ms CPU (-94.2%)**. Allocation is cumulative per discovery, not peak memory. Live heap deltas after GC with the ID map held (one process per point) at 100/200/400/800 statements were **155,240 / 522,040 / 2,050,280 / 7,965,672 B** before and **45,080 / 71,224 / 128,984 / 219,144 B** after. This is consistent with retaining one layout and small edits, not an entire replacement per key.

## How close to the measured hardware reference?

- Independent compatible hash streams consume 15,872,000 padded bytes (27.626 ms). Sharing complete prefix blocks leaves 3,902,976 padded bytes. A raw stream of that size costs 6.850 ms; branching and checking all 800 results costs 6.957 ms. A 64 MiB copy took 3.500 ms (19.2 GB/s); copying 7,646,508 output bytes once at this rate would take 0.399 ms.
- The candidate edit walk including print work took 2.508 ms. The separate printer control was 1.490 ms, not added a second time. The hash-plus-walk reference is **9.465 ms**. Actual discovery was **1.08×** this reference (target below 1.5×). This is a measured serial reference for the existing format and toolchain, not a universal physical lower bound.
- A loader-only `--match '^$'` CLI control took 164.887 ms CPU. Creating, writing and removing 800 prebuilt files took 295.565 ms. The separate full generation control used 475.856 ms. The operations and cache states differ; do not subtract their medians as if identical. Generation without selection already skipped ID discovery in v2.10.48. No test-execution speedup was measured.

## Engine

| Work | v2.10.48 CPU (ms) | Candidate CPU (ms) | Change | v2.10.48 bytes allocated | Candidate bytes allocated |
|---|---:|---:|---:|---:|---:|
| ids-spaces | 177.460 | 10.248 | -94.2% | 209,235,636 | 1,580,370 |
| ids-mixed | 186.169 | 9.250 | -95.0% | 208,916,309 | 1,521,674 |
| ids-repeated | 187.556 | 22.257 | -88.1% | 210,098,269 | 1,553,933 |
| ids-tabs | 34.286 | 2.864 | -91.6% | 60,862,681 | 1,395,874 |
| ids-same | 36.886 | 3.210 | -91.3% | 55,752,234 | 1,368,965 |
| ids-unflat | 603.662 | 2.212 | -99.6% | 186,514,408 | 1,396,048 |
| ids-empty | 630.820 | 1.511 | -99.8% | 225,120,440 | 966,448 |
| walk-spaces | 5.226 | 2.508 | -52.0% | 8,722,717 | 946,852 |
| checksums | 34.722 | 9.527 | -72.6% | 8,870,526 | 1,081,498 |
| reverse800 | 3.370 | 0.169 | -95.0% | 5,441,312 | 180,968 |
| reverse3200 | 41.789 | 0.719 | -98.3% | 88,179,744 | 789,768 |
| dense800 | 2.454 | 0.162 | -93.4% | 4,111,136 | 148,832 |
| dense3200 | 35.258 | 0.866 | -97.5% | 66,322,072 | 591,880 |
| interleaved3200 | 37.114 | 0.756 | -98.0% | 66,409,052 | 1,784,536 |
| interleaved6400 | 150.231 | 2.557 | -98.3% | 277,381,888 | 6,201,240 |
| near3200 | 0.534 | 0.249 | -53.3% | 562,008 | 250,896 |
| near12800 | 1.851 | 0.996 | -46.2% | 2,760,376 | 986,608 |
| near100000 | 17.488 | 9.165 | -47.6% | 25,356,472 | 7,608,432 |
| rotate12800 | 2.625 | 2.130 | -18.9% | 4,360,472 | 3,438,776 |
| rotate99968 | 25.093 | 24.684 | -1.6% | 37,401,368 | 26,699,528 |
| sparsemove | 31.104 | 38.890 | +25.0% | 37,401,464 | 26,804,536 |
| boundary | 28.865 | 35.150 | +21.8% | 37,401,480 | 26,030,728 |
| skew | 851.969 | 24.926 | -97.1% | 125,593,656 | 12,465,600 |
| skewrev | 815.392 | 24.849 | -97.0% | 60,968,792 | 12,447,424 |
| io | 269.218 | 295.565 | +9.8% | 236,864 | 236,864 |
| emit | 333.818 | 288.742 | -13.5% | 16,894,936 | 9,106,552 |

`near` loses two matches. `rotate` moves 17 positions on a 64-symbol cycle. `sparsemove` and `boundary` move 17 identical lines across 100,000 lines (80 and 16 cycles). `skew` compares two 250,000-line runs with 500 alternating pairs; `skewrev` swaps the arguments. The latter two check lengths; the independent oracle also compares both sequences on 32,000 smaller unequal pairs. `io` measures prebuilt files; `emit` adds the walk, checksums and materialization.

**Limits:** Dense packed traceback remains quadratic at fixed word size. On an [alternating unlike-length control](measurements/alternating.json) (1,000 vs 1,000,000 lines without long runs), CPU was 1,625.677 → 184.918 ms and total allocation 116,274,008 → 176,316,896 B. The packed history alone is about 128 MB. Whole-node printing for unsupported layouts and processing distinct hash suffixes can still do quadratic work. The two sparse moves used 22–25% more median CPU than the release despite using less memory. The 930 ms result was an intermediate regression, not the release baseline.

## Select one saved ID

`--no-exec --run-mutant-id` exercises discovery. We kept the temporary directory to check the name and bytes of each selected file after timing. All 20 timed runs produced exactly `fixture.go.399` with the expected SHA-256. The source stayed unchanged. [Raw samples](measurements/selection.json)

| Input | v2.10.48 CPU (ms, range) | Candidate CPU (ms, range) | v2.10.48 wall (ms, range) | Candidate wall (ms, range) |
|---|---:|---:|---:|---:|
| spaces-800 | 368.5 (364.0–388.9) | 181.1 (156.6–198.3) | 597.3 (550.9–737.1) | 191.2 (178.6–216.7) |
| repeated-800 | 380.4 (357.1–395.3) | 183.5 (177.8–214.8) | 609.5 (491.3–705.6) | 201.0 (184.7–216.3) |

## Warm `--no-exec` without selection

| CLI input | Files | v2.10.48 CPU (s) | Candidate CPU (s) | v2.10.48 wall (s, range) | Candidate wall (s, range) |
|---|---:|---:|---:|---:|---:|
| spaces-800 | 800 | 0.441 | 0.435 | 1.032 (0.843–1.145) | 0.987 (0.776–1.619) |
| mixed-800 | 800 | 0.475 | 0.444 | 2.122 (1.555–2.870) | 2.233 (1.123–2.388) |
| repeated-800 | 800 | 0.400 | 0.390 | 1.066 (0.681–3.528) | 1.239 (0.762–2.006) |
| tabs-800 | 800 | 0.431 | 0.383 | 1.297 (1.119–1.408) | 1.123 (1.025–2.080) |
| tree | 6,416 | 5.077 | 5.134 | 27.650 (14.878–38.740) | 26.238 (18.083–32.926) |

Count and SHA-256 include filenames and bytes in a separate validation run. The real-tree input is the v2.10.48 source archive. Overlapping ranges do not establish a speedup. [Raw measurements](measurements/fullcli.json) · [CPU profile](measurements/newx.cpu.txt) · [Allocation profile](measurements/newx.mem.txt)

## Replay

Use the `replay` directory from this evidence commit in an empty scratch area. Use full local clones of the two repositories, Go 1.26.12 on macOS, Bash and Python 3.9+. The first run needs Go module dependencies. Export absolute clone paths as `MUTAGO` and, for the optional port comparison, `PORT`. Use the commit in the PR or the corresponding release tag; require the tree above for the candidate. From inside `replay`:

```bash
set -euo pipefail
export GOMAXPROCS=1 GOTOOLCHAIN=go1.26.12 GOFLAGS=-buildvcs=false
mkdir released work
git -C "$MUTAGO" archive v2.10.48 | tar -xf - -C released
git -C "$MUTAGO" archive ceea29da7ebf82af984fd59a34be7728873078a7 | tar -xf - -C work
bash run.sh | tee run.log
python3 alternating.py
python3 selection.py
```

The optional comparison needs the port candidate tree after the sync PR or v2.10.51 is available:

```bash
mkdir port-release port
git -C "$PORT" archive v2.10.50 | tar -xf - -C port-release
git -C "$PORT" archive 751d96791e33e5f147103b99d8cf9416bf415f9c | tar -xf - -C port
bash port.sh
```
