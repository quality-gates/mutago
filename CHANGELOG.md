# Changelog

All notable changes to this project will be documented here.

Format follows [Keep a Changelog](https://keepachangelog.com/en/1.0.0/). This project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [v2.10.49] (2027-01-02)

### Changed
- Use less time and memory to identify statement removals in wide blocks and compare reordered lines. Saved mutant IDs, blacklist checksums, and generated source stay the same.

## [v2.10.48] (2027-01-02)

### Fixed
- Hash-lock documentation dependencies and stop persisting deployment credentials; run module, vulnerability, and release builds on the same patched Go 1.26.12 toolchain.

### Changed
- Skip unused stable IDs in `--no-exec` runs and avoid comparing lines that cannot match when computing IDs for wide edits. Stable IDs, checksums, and generated source are unchanged (#347).
- Speed up mutant generation: resolve each file's repository-relative path once per run instead of evaluating symlinks for every mutant, and compute stable mutant IDs from only the lines an edit touches instead of copying and diffing the whole file per edit. Mutant IDs and checksums are unchanged.

## [v2.10.47] (2026-12-25)

### Fixed
- Build with cgo on Linux ARM64. Mutago now saves the original source bytes and permissions without a dependency on `syscall.Dup2`.
- Run the development checks from a standalone checkout. The dev image includes the CLI and check tools, and `make test` selects this module's packages.
- Count a mutant as killed when `go test` reports a failing test whose diagnostic includes `signal: killed`. A test binary killed without a reported test failure still counts as an error (#399).
- Stop recursive directory patterns such as `./...` at nested Go modules, as `go list` does, so an unrelated nested module no longer aborts the run with a package load error (#403).
- Custom `--exec` runs no longer wait indefinitely after `--exec-timeout` when descendants hold stdout or stderr open. On Unix, mutago also kills descendants in the runner's process group (#401).

### Changed
- Speed up `statement/remove` by keeping the AST identifier index sorted and using binary search to check covered ranges (#409).
- Reduce the size of the development image by building the Git hook tools in a separate stage.
- `./...` no longer mutates nested modules listed in `go.work`; name them as extra targets (`./... ./tools/...`). In a repository with `go.work` but no root `go.mod`, `./...` now exits 3 with no source files, so name each module (#403).

## [v2.10.46] (2026-12-05)

### Fixed
- Reject a zero `-count`/`-test.count` in `--test-flags` with exit 3 in every run that passes flags to `go test`, before any test execution. Before, only adaptive-timeout runs rejected it; other runs let `go test -count=0` run no tests and exit 0, so every mutant escaped and the run reported 0% with exit 0 (#394).
- Count a test binary killed by a signal (`signal: killed` with `go test` exit 1) as an error, not a kill, so a crashed test run cannot inflate the mutation score. The signal text stays in `--debug` output (#388).
- Run each `--per-test` profiling binary in its own package directory with a matching `PWD` (resolved via `go list -f {{.Dir}}`), so tests that read `testdata/` or other package-relative paths record coverage when `mutago` is invoked from outside the package or with `--test-recursive` (#374).
- Find changed lines for `--git-diff-lines` whatever the user's git config sets for `git diff` output (color, path prefixes, external diff, relative paths, textconv, quoted non-ASCII paths). Before, any of those settings made the run find no changed lines and exit 0 with an empty score instead of testing the change (#353).
- Correct the agentic `expression/remove` description and kill hint to describe replacing an operand of `&&` or `||` with `true` or `false`, including multi-line diffs, instead of telling the reader to assert a side effect (#369).
- Suppress diffs printed by the bundled custom exec scripts when `--no-diffs` is passed, by forwarding it as `MUTATE_NO_DIFFS`. Arbitrary custom exec output is not filtered (#356).
- Resolve `--coverage` profile paths against every module in a `go.work` workspace, so covered mutants are no longer reported as not covered and `--fail-on-escaped` exits 4 when one escapes (#352).
- Keep the indentation of a replaced statement in mutant diffs, so a closing brace no longer appears to move out of its block (#354).
- Make the case-expression coverage equivalence test deterministic by running it with one worker and reporting the mutant diff and output when coverage-on/off statuses differ, so a flaky subprocess run under load no longer fails the suite without a diagnosis (#368).

## [v2.10.45] (2026-11-23)

### Fixed
- Include changed files after oversized diff lines in `--git-diff-lines` runs.

## [v2.10.44] (2026-11-19)

### Fixed
- Keep coverage parsing proportional to the number of profile lines. A profile line declares a span of covered lines, which the parser now stores as a span instead of inserting one entry per line. A 53-byte crafted profile declaring a 2.1-billion-line span used to run for minutes or never finish; it now parses in microseconds with identical coverage answers.

## [v2.10.43] (2026-11-16)

### Changed
- Share source-path suffix matching between coverage and changed-line filtering.
- Make mutation-testing lifecycles explicit and add bounded verification for their transitions.

### Fixed
- Direct escaped-mutant failures to improve tests instead of suggesting baseline acceptance (#355).
- Keep verification guide commit references usable after squash merges.
- Keep mutation annotations scoped to their source file.
- Prevent an in-flight package load from repopulating a cleared cache.

## [v2.10.42] — 2026-11-07

### Fixed
- Keep covering tests eligible when recursive per-test package paths would otherwise share a temporary binary (#365).

## [v2.10.41] — 2026-11-07

### Added
- Record the 2026-11-02 CLI exploratory testing pass.
- Add a formal verification skill for source restoration by the bundled custom exec scripts.

### Changed
- Remove obsolete engine mutation materialization helpers (#225).

### Fixed
- Keep source files unchanged when bundled custom exec scripts time out or are cancelled (#360). The scripts now require `overlay.sh` beside them.
- Count only killed mutants as kills, exit 3 on execution errors, and preserve baselines on incomplete runs (#361). Scores may fall, and per-mutator JSON includes an `errored` count.

## [v2.10.40] — 2026-10-26

### Fixed
- Resolve the mutant runner once per run. Custom `--exec --coverage` now keeps `--test-flags`; unsupported `--per-test`, adaptive timeout, and unused test flags warn on stderr instead of disappearing silently (#341).

## [v2.10.39] — 2026-10-26

### Changed
- Mutant status lines, diffs, and the progress line now go through one run listener. The engine's status lines go to its own stdout, not the process's. `INTERNAL ERROR` lines now follow the `x` status filter and end with a frame line, like other errored mutants (#261).

## [v2.10.38] — 2026-10-23

### Changed
- Completed mutant results now have one owner inside the engine. Each outcome's count comes from its list, so the summary, quality gates, and per-mutator breakdown always describe the same mutants. Output and scores are unchanged (#337).

## [v2.10.37] — 2026-10-21

### Fixed
- Load target packages under Go 1.27.2 and later. `golang.org/x/tools` is now v0.52.0, which reads export data version 5; v0.49.0 could not, so type-dependent mutants were lost. A new CI job runs mutago on a stdlib-importing package under the latest Go 1.27.x (#332).

## [v2.10.36] — 2026-10-21

### Fixed
- Stop with a tool error (exit 3) and package diagnostics when target packages have load or type errors, rather than silently dropping type-dependent mutants (#331).

## [v2.10.35] — 2026-10-20

### Fixed
- `--coverage` now runs `select/case-remove`, `select/default-remove`, and the right-operand `expression/remove` in a case condition when the enclosing `switch` or `select` is covered. The coverage anchor is now read from the unmutated file, so it no longer misses these mutants once the mutation is applied. Go 1.27 coverage profiles made them show as `NOT COVERED` (#326).

## [v2.10.34] — 2026-10-20

### Fixed
- The changed-code mutation gate (`scripts/check-change.sh`, used by pre-push and CI) now allows 120 seconds per test run instead of 30. Under `GOMAXPROCS=1` with a cold cache, the `internal/coverage` baseline could exceed 30 seconds and stop the gate with a tool error (#239).

## [v2.10.33] — 2026-10-19

### Fixed
- Keep paired physical and coverage locations for mutations. Git scope, snippets, console links, and CI annotations now use physical lines in files with `//line` directives; legacy report fields and mutant IDs stay unchanged (#304).

## [v2.10.32] — 2026-10-19

### Fixed
- `--coverage` now runs mutations in `switch`, type-switch, and `select` case conditions when the enclosing statement header is covered. Go coverage profiles do not emit separate ranges for clause expressions, so these mutations were previously reported as `NOT COVERED` (#297).

## [v2.10.31] — 2026-10-18

### Fixed
- On Windows, multi-package targets (such as `./...`) now group target files by their directory and match `exclude_dirs` using slash-normalized paths. Before, `path.Dir` collapsed all files into one package tested only by the first package's tests, and `exclude_dirs` never matched backslash paths (#319).

## [v2.10.30] — 2026-10-16

### Fixed
- Ctrl-C, SIGTERM, or an `Engine` caller's deadline now stops the baseline check, the `--coverage` run, and `--per-test` listing, compiling, and profiling. Before, only mutant runs stopped; these steps kept going, and adaptive baseline timing could wait up to 300 seconds. mutago now exits with a tool error (3), starts no more per-test runs, and does not fall back to the full suite. The temp directory is still removed, or kept with `--do-not-remove-tmp-folder` (#305).

## [v2.10.29] — 2026-10-15

### Fixed
- `--no-exec` writes the mutated files again (one per mutant in the temp dir, kept with `--do-not-remove-tmp-folder`). It no longer runs quality gates, writes reports, or updates the baseline. Before, it wrote no mutants, could exit 4 from a gate on an empty report, and `--update-baseline` wiped the baseline file (#312).
- `--git-diff-lines` now finds changed lines when `go.mod` is in a subdirectory of the repository. Before, it found no mutants there, so a changed-code gate with `--ignore-msi-with-no-mutations` passed without testing anything. `--logger-gitlab` paths now include the module's directory (for example `svc/calc.go`), and `--logger-github` paths no longer start with `../` when the checkout path goes through a symlink. Mutant IDs and baselines are unchanged (#311).

## [v2.10.28] — 2026-10-12

### Fixed
- `--per-test` no longer trusts a partial coverage map. If any test's coverage profile is missing, empty, or unreadable, mutago drops the map and runs the full suite for every mutant, and `--verbose` names the test and profile. Before, that test looked like it covered nothing, so it could be left out of mutant runs and let mutants escape. A failing test that still writes a valid profile counts as before (#306).

## [v2.10.27] — 2026-10-10

### Fixed
- The custom mutator guide now builds from a full mutago clone with an external module, explains the internal-package restriction, and uses an example that does not duplicate a built-in mutator (#300).

## [v2.10.26] — 2026-10-09

### Fixed
- Mutants that make the same change to identical lines in one file now get distinct stable IDs. Before, they shared one ID, so a baseline that accepted one escape also hid new escapes at the other sites from `--fail-on-escaped`, and `--run-mutant-id` ran all of them. The engine now assigns each mutant its ID once, at discovery; the baseline, agentic `id`, GitLab `fingerprint`, and `--run-mutant-id` all use it. Existing baselines stay valid except for the second and later members of a same-text group: re-run `--update-baseline` to record those (#274).
- `statement/return` now lists the variables it keeps alive in source order. Before, a return that used several such variables could produce a different mutant text, checksum, and ID on each run.

## [v2.10.25] — 2026-10-08

### Changed
- Local repair checks, pre-push, and PR CI use one changed-line self-mutation gate in `scripts/check-change.sh`. Main CI keeps full-tree mutation testing. MSI thresholds and mutant timeouts are unchanged.

### Fixed
- `--git-diff-lines` now uses the full remote-tracking ref from `origin/HEAD` by default, avoiding mutations to unchanged target-branch code and working when there is no local base branch (#288).

## [v2.10.24] — 2026-10-08

### Fixed
- Running mutago from outside the targets' module (from a parent directory or an unrelated module) now tests the targets' package. Before, `go` ran in the current directory, could not resolve the package, and tested the current directory instead, which gave a false mutation score. Targets in more than one module, or in no module, are now a tool error (exit 3) (#287).

## [v2.10.23] — 2026-10-07

### Fixed
- `--run-mutant-id` now chooses scope once, at discovery, with `--git-diff-lines`, `--blacklist`, and duplicate edits. Mutants outside that scope are not written, classified, printed, or counted. `--coverage` no longer reports them as NOT COVERED, and `--dry-run` counts the same set a real run admits (#276).
- Skip numeric length and capacity arguments in `make` calls with qualified (`pkg.T`) and generic (`T[...]`) types, avoiding uncompilable `numbers/decrementer` mutants (#283).
- `mutator-disable-next-line` and `mutator-disable-regexp` now suppress `statement/defer-remove`, `concurrency/goroutine-remove`, `statement/remove-self-assign`, `select/case-remove`, `select/default-remove`, and `composite/field-clear` on the annotated line. Before, these mutants were still run and scored (#284).

## [v2.10.22] — 2026-10-05

### Changed
- `mutator-disable-next-line` and `mutator-disable-regexp` annotations now accept the trailing-`*` wildcard (such as `numbers/*`) that `--disable` and config already accept. Before, the wildcard silently did nothing in annotations. All of these names now go through one matcher, `mutator.Selector` (#277).

## [v2.10.21] — 2026-10-04

### Fixed
- `--per-test` now applies build flags from `--test-flags` (such as `-tags`, `-race` and `-ldflags`) when it lists packages and tests. Before, a test behind a build tag was left out of the per-test map, so the `-run` filter skipped it and mutants it would catch escaped. `--count` is now treated the same as `-count` (#275).
- Warn on stderr when a `--disable`, `disable_mutators`, or `enable_mutators` name matches no mutator, and when an `ignore_source_lines` regex does not compile. Before, these were ignored silently. The README annotation example now uses `numbers/incrementer` instead of the non-existent `increment` (#270).
- Apply `ignore_source_lines` to statement mutations at each mutation's source position, without suppressing other statements in the same block (#269).
- `numbers/decrementer` now skips zero in indexes, slice bounds, array lengths, channel capacities, and shift counts, avoiding mutants that fail to compile (#264).

## [v2.10.20] — 2026-10-02

### Fixed
- `numbers/incrementer` no longer mutates integer literals equal to `math.MaxInt64` (such as untyped `const Max = 9223372036854775807`). Before, `+1` wrapped to `-9223372036854775808`, so the mutant failed to compile in unsigned contexts and was skipped (#265).

## [v2.10.19] — 2026-09-30

### Changed
- On macOS, each worker reuses one test-binary file so the system does not re-check every mutant executable. On the example package this cut wall time by 34% with 8 workers (8.9 s to 5.9 s) and by 46% with `--coverage` (9.4 s to 5.1 s). Scores were unchanged. Other systems are unchanged.

## [v2.10.18] — 2026-09-28

### Fixed
- With `--test-recursive`, `--per-test` now maps the tests of every subpackage too, built with `-coverpkg` for the target. Before, its `-run` filter left out subpackage tests, so a mutant that only a subpackage test catches escaped (#250).

## [v2.10.17] — 2026-09-28

### Added
- CLI exploratory testing report and evidence for coverage gates, per-test filtering, and changed-line runs.

### Fixed
- A bare `// mutator-disable-next-line` and a pattern-only `// mutator-disable-regexp <pattern>` now disable every mutator on the target lines. Before, an omitted mutator list suppressed nothing and said so silently (#221).
- Clean up test-generated temporary source files (`*.tmp`) and restore in-place mutated sources after integration test runs, preventing leftover untracked files such as `example/sub/sub.go.tmp` (#241).
- Mutant IDs no longer depend on how a file target is spelled. `./a/b.go`, `a/b.go`, an absolute path, a package target, and `b.go` run from inside `a/` now give the same ID, so baseline matching, `--run-mutant-id`, the agentic and GitLab reports, and GitHub annotations all agree (#248). IDs from canonical module-relative paths do not change. A baseline entry that was accepted from a `./`-prefixed or subdirectory-relative target can now show up as a new escape: examine each such entry before you update the baseline, rather than re-accepting every current escape.
- With `--test-recursive`, the baseline pre-flight and `--coverage` runs now target `<package>/...` like the mutant runs, and coverage uses `-coverpkg` so subpackage tests count. Before, they checked fewer tests than the mutants ran. A failing subpackage test now stops the run with exit 3 (#235).

### Changed
- The baseline pre-flight and `--coverage` runs now pass `-vet=off` by default, like mutant runs. A `-vet` in `--test-flags` wins in all three (#235).
- Engine writes to injected stdout and stderr writers are serialized, making ordinary non-thread-safe writers safe with multiple workers (#240).
- Mutant `go test` runs now pass `-failfast`, so a killed mutant stops at its first failing test. On a 39-mutant `internal/coverage` workload this cut wall time by 43% and CPU time by 46% with identical results. Override with `--test-flags=-failfast=false`.
- Bumped the `messgo` CI quality gate and pre-commit hook from `v0.1.9` to `v0.5.0`, and refactored the six functions it newly flagged (too many return values, and one cognitive-complexity hit). No behaviour change.
- The engine now sends all console output through its injected stdout and stderr writers. Before, some messages went straight to the terminal: baseline failures, quality-gate failures, GitHub annotations, per-test progress, `--debug` test output, custom `--exec` output, and worker errors. CLI output is unchanged.

## [v2.10.16] — 2026-09-23

### Fixed
- Apply `ignore_source_lines` and mutation annotations to physical source lines when `//line` directives alter reported positions, avoiding missed or mis-targeted exclusions (#224).
- Prevent empty coverage-profile filenames from making coverage and per-test lookups match unrelated files, and distinguish empty suffix keys from misses in git-diff resolution (#223).
- Strip LF and CRLF terminators before matching `mutator-disable-regexp` patterns so end-of-line anchors work on all source lines (#220).
- Correct the agentic JSON `description` text for `arithmetic/assignment`, `loop/break`, and `loop/range_break` so it matches what each mutator actually does (#208).

## [v2.10.15] — 2026-09-18

### Fixed
- `select/default-remove` now skips select statements whose only clause is `default`, preventing an empty `select {}` mutant that blocks until timeout (#209).

## [v2.10.14] — 2026-09-18

### Fixed
- `astutil.structTypeExpr` now returns `nil` instead of synthesizing an unimported package selector when a struct type's package is only transitively imported (reachable through another package but not directly imported in the mutated file), preventing uncompilable mutants such as `pkg_c.CustomError{}` referencing an unimported `pkg_c` (#207).
- Branch mutators (`branch/if`, `branch/else`, `branch/case`) and `statement/remove` now check for unsafe imports before mutating, preventing uncompilable mutants when an imported package's sole reference is dropped (#202).
- `astutil` no longer builds zero-value struct literals for unexported types owned by another package, so `statement/return` and the terminating `branch/*` mutators stop emitting references such as `b.secret{}` that cannot compile (#201).
- `arithmetic/assignment` now skips mutating `<<=` and `>>=` to `=` when an untyped constant shift count overflows the left-hand side type (e.g. `int8` `x <<= 200`), preventing uncompilable mutants and false kills (#200).
- `numbers/incrementer` now skips incrementing literal magnitudes at signed integer minimum boundaries under unary minus (e.g. `int8(-128)`, `int16(-32768)`, `int32(-2147483648)`), preventing uncompilable mutants and false kills (#199).
- Align agentic JSON documentation with emitted data: describe `msi` as a 0–1 ratio matching summary JSON and update the example and schema tables in `docs/json-outputs.md` and `README.md` (#167).
- Allow `mutator-disable-regexp` patterns to contain spaces so the trailing mutator list is parsed correctly (#166).
- Honor line (`// mutator-disable-next-line`) and regexp (`// mutator-disable-regexp`) annotations for `statement/return` mutations on return statements (#165).
- `--dry-run` now applies `--git-diff-lines` and `--git-diff-base` filtering so reported dry-run mutation counts match what a real run executes on changed lines (#164).
- Unknown `--run-mutant-id` values now report an error and exit 3 instead of silently succeeding (#163).
- `internal/engine.classifyGoTestResult` now classifies `[setup failed]` package errors as SKIP instead of KILLED, preventing false kills and inflated MSI when `go test` fails during package initialization or load (#160).
- `select/case-remove` and `select/default-remove` now skip mutations that would leave local variables or imports unused, preventing uncompilable mutants and false kills (#159).
- `arithmetic/assign_invert` now skips mutating `*=` to `/=` when the right-hand operand is constant zero, preventing compile-time division by zero errors and false kills (#158).
- `scripts/exec/test-mutated-package.sh` and `scripts/exec/test-current-directory.sh` now report mutants that fail to compile as SKIP instead of KILLED. `go test` exits 1 for a build failure just as it does for a failing test, so both scripts credited uncompilable mutants as kills and inflated MSI (#157).
- `astutil.zeroExprForType` now unaliases `*types.Alias` (Go 1.24+) so `statement/return` and terminating `branch/if`, `branch/else`, and `branch/case` mutations apply to functions returning type aliases (#156).
- `numbers/decrementer` and `numbers/incrementer` now inspect type information to avoid emitting out-of-range literals at typed integer boundaries (e.g. uint 0, byte 255), preventing uncompilable mutants and false kills (#141).
- `arithmetic/base` now skips mutating `*` to `/` when the right-hand operand is constant zero, preventing compile-time division by zero errors and false kills (#140).
- `arithmetic/assignment` now skips mutating `<<=` and `>>=` to `=` when the shift count type is not assignable to the shifted variable, preventing uncompilable mutants and false kills (#139).
- `arithmetic/negate` now skips signed integer minimum boundary constants (such as `-128`, `-32768`, `-2147483648`, `-9223372036854775808`) where positive inversion produces integer constant overflow, preventing uncompilable mutants and false kills (#138).
- `expression/context-nil`, `composite/field-clear`, and `loop/condition` now skip mutations that would leave local variables or imports unused (#137).
- `astutil.CreateNoopOfStatements` now skips uninstantiated generic functions and types when synthesizing no-op assignments, preventing uncompilable mutants and false kills on generic code (#136).
- `--timeout-coefficient` now measures the clean suite under a generous timeout before applying `--exec-timeout`, so a green suite slower than the fixed timeout no longer dies in pre-flight with exit 3 (#135).

## [v2.10.12] — 2026-09-11

### Fixed
- Ship the darwin release archives and checksums that v2.10.10 and v2.10.11 lack. Those releases were created by hand before the `Release` workflow ran, and GitHub release immutability prevents attaching assets afterwards. No code changes since v2.10.11.
- Correct the release step in `CLAUDE.md`: push the tag and let the `Release` workflow create the release; only edit its notes afterwards.

## [v2.10.11] — 2026-09-11

### Added
- Resource-safe mutation guidance in `CLAUDE.md` for Fleet runs: set `GOMAXPROCS=1`, pass `--workers=1`, use a finite `--exec-timeout`, and cap CPU/memory in development containers (#123).

## [v2.10.10] — 2026-09-11

### Fixed
- Clean up temporary mutation directories and overlay files upon process interruption (SIGINT / SIGTERM) unless `--do-not-remove-tmp-folder` is set (#134).
- Emit an informative diagnostic and usage hint when a value-taking string flag consumes what looks like a target package, directory, or Go file, leaving positional targets empty (#130).
- Respect the documented `json_output: false` default when no config file is supplied, so normal runs do not write `report.json` (#133).
- Apply documented `true` defaults for `skip_without_test` and `skip_with_build_tags` when running unconfigured or when omitted from a configuration file (#132).
- Expose mutation checksums in debug output and JSON reports so `--blacklist` files can be populated from a run (#131).

## [v2.10.8] — 2026-09-11

### Fixed
- Forward execution timeout to baseline test execution when `--coverage` is enabled (#129). Previously, `go test -coverprofile` inherited Go's default 10-minute test timeout without applying `--exec-timeout`, allowing test suites that exceeded the configured execution timeout to pass the baseline run silently while subsequent mutant runs timed out, causing all mutants to be falsely reported as killed with 100% MSI.
- Prevent format verb interpretation when displaying error strings without formatting arguments in CLI error reporting.

## [v2.10.7] — 2026-09-10

### Changed
- Bump Go toolchain pin from 1.26.5 to 1.26.6 in `go.mod` and the release workflow, clearing three reachable standard-library vulnerabilities (GO-2026-6091, GO-2026-6090, GO-2026-5972) (#118).

## [v2.10.5] — 2026-09-10

### Fixed
- `numbers/incrementer` now emits valid non-decimal literals at the `int64` maximum boundary (#117).

## [v2.10.4] — 2026-09-10

### Fixed
- Package discovery now includes cgo-backed Go source files (#115).
- `statement/return` and terminating branch fallbacks now preserve local aliases for imported struct zero values (#116). Mutants that fail to build are skipped instead of reported as test-killed.

## [v2.10.3] — 2026-09-09

### Changed
- Bump Go module dependencies, including `golang.org/x/tools` 0.45.0 → 0.49.0 and `github.com/stretchr/testify` 1.11.1 → 1.12.1 (#40).
- Bump GitHub Actions used in CI and the release workflow (#96).

## [v2.10.2] — 2026-09-08

### Fixed
- Mutant deduplication is now position-aware (#103). The dedup key hashed only the original node text and the replacement, so identical mutations anywhere in the run collapsed into one — every `0` → `1` literal in a codebase was tested exactly once, inflating MSI and hiding untested code. The key now includes the file and the edit's byte offsets, so mutants are deduplicated only when they produce byte-identical edits at the same location in the same file. **Note: `--blacklist` checksums generated by previous versions are invalidated** and must be regenerated.

### Changed
- `--dry-run` output no longer claims "identical mutations across files are deduplicated"; only byte-identical edits at the same location are.

## [v2.10.1] — 2026-09-08

### Fixed
- `branch/if`, `branch/else`, and `branch/case`: emptying a terminating branch no longer yields a `missing return` compile error (#104). When the branch is part of the enclosing function's terminating statement, the mutant keeps a zero-value `return` so tests can still catch the no-op path instead of reporting a false kill.
- `statement/return`, `expression/remove`, `composite/field-clear`, and `expression/error-guard`: prevent uncompilable mutants that leave local variables or imported packages unused (#105). `statement/return` now emits a preceding `_ = x` assignment when zeroing a return value that was the sole use of a local variable, and skips mutations that remove the only reference to an imported package in the file. `expression/remove`, `composite/field-clear`, and `expression/error-guard` skip operand, field, or condition mutations that would leave local variables or imports unused, eliminating false kills.
- `astutil`: only initialize selector expressions as composite literals if the selector resolves to a type name (#97). Struct field selectors whose underlying types are composite (such as slice, map, array, or struct) are now preserved as ordinary value expressions (e.g. `_ = r.items` instead of `_ = r.items{}`), preventing uncompilable mutants that resulted in false kills.
- Translate standard test runtime flags to `-test.` prefixed flags when executing compiled test binaries for `--per-test` coverage profiling (#98). Previously flags like `-count=1` or `-failfast` passed via `--test-flags` were forwarded without the mandatory `-test.` prefix, causing the test binary to exit with an error and silently breaking `--per-test` profiling.
- `expression/recover-clear`: rewrite `recover()` to `func() any { return nil }()` instead of `any(nil)`, preventing invalid Go type conversion compile errors in `defer` and `go` statements that caused unexercised mutations to be falsely reported as killed.
- Mutant test runs now pass `-vet=off` to `go test` by default (#106). `go test` runs a `go vet` subset that exits 1 on any diagnostic, so a mutant that merely tripped vet (such as `expression/logical` producing a suspect `&&`) was reported as KILLED even though no test failed. Pass `-vet` via `--test-flags` to re-enable it; the baseline pre-flight and coverage runs (original code) still run vet.
- Release workflow: install Go via `actions/setup-go` in smoke test jobs so that smoke testing packaged binaries on macOS runners can locate `go` during package loading.

## [v2.10.0] — 2026-09-06

### Added
- `--version` (`-v`) CLI flag to print mutago version and exit 0.
- Homebrew deployment pipeline publishing macOS darwin archives to `quality-gates/homebrew-tap`.
- Production (`Dockerfile`) and development (`dev.Dockerfile`) Dockerfiles.

## [v2.9.5] — 2026-09-03

### Fixed
- `arithmetic/base` and `arithmetic/assign_invert` no longer mutate string concatenation (`+`) or addition assignment (`+=`), avoiding uncompilable string subtraction operations.
- `statement/return` no longer produces equivalent mutants for empty raw string literals (`` ` ``).
- `statement/remove` and `statement/remove-self-assign` now recognize statements inside `select` cases (`*ast.CommClause`).
- `statement/defer-remove` and `concurrency/goroutine-remove` now recognize `defer` and `go` statements inside `switch` cases (`*ast.CaseClause`).
- `expression/remove` no longer produces diff-less equivalent mutants when operands in `&&` are already `true` or in `||` are already `false`.
- `numbers/decrementer` and `numbers/incrementer` now support modern numeric literals (digit separators `_`, hex `0x`, binary `0b`, and octal `0o`).

## [v2.9.4] — 2026-09-03

### Fixed
- AST identifier extractor no longer generates invalid blank assignments (`_ = ...`) for interface or non-composite type selectors in type assertions and conversions.
- Quality gate evaluations (`--min-msi` and `--min-covered-msi`) now use an epsilon tolerance to prevent false gate failures caused by floating-point precision inaccuracies.
- `loop/break` mutator now scopes mutations strictly to loops, ignoring `break` statements inside top-level `switch` or `select` blocks that would otherwise produce invalid `continue` statements.
- Baseline `MutantID` now preserves decrement (`--`) and pre-increment (`++`) expressions by requiring a space in diff header checks (`--- ` and `+++ `).
- `expression/string-literal` mutator no longer generates equivalent mutants for empty raw string literals (``` `` ```).

## [v2.9.3] — 2026-09-01

### Fixed
- Adaptive timeout baselines now bypass Go's test-result cache, preventing cached coverage runs from producing false killed mutants. Failed coverage runs now stop with a tool error instead of using partial profiles.
- `--coverage` no longer skips mutations inside package-level `const`/`var`/`type` declarations as NOT COVERED (#83). Go's coverage profile never instruments such non-executable declarations, so mutago wrongly filtered their mutations out even when a test asserted the exact value and would kill them. Mutations at package-level declarations are now always executed (scored killed/escaped), not skipped.
- `--coverage` now honors `//line` directives when classifying coverage (#84). A `//line` directive shifts Go's coverage-profile line (and, for a named directive, filename) attribution, but mutago looked up coverage using the physical file path, so covered mutations on directive-shifted lines were classified NOT COVERED and skipped — understating MSI and inflating covered-code MSI. The coverage lookup now consults the directive-adjusted filename and falls back to a line-anywhere search when the position was directive-shifted.
- A broken (non-compiling) package no longer reports a false-green 100% MSI (#85). `go test` exits 1 for a build failure, which mutago mapped to KILLED, so an uncompilable package reported every mutant killed and exit 0. A baseline pre-flight check now runs by default: mutago runs the unmutated test suite once first and exits with a tool error (exit 3) if it fails, so a broken baseline fails fast instead of producing a meaningless score.

### Changed
- The baseline pre-flight check (formerly opt-in via `--noop`) is now always on by default for normal runs. It is skipped under `--coverage` (the coverage build is the baseline), `--no-exec`, `--dry-run`, or a custom `--exec`. The `--noop` flag is kept for backward compatibility and has no effect.

## [v2.9.2] — 2026-08-31

### Fixed
- `// mutator-disable-regexp` directives now match the final line of a source file even when the file has no trailing newline. Previously `bufio.Reader.ReadString` returned that line together with `io.EOF` and the loop discarded it, so regex annotations on the last line were silently ignored.
- The `std` target pattern now resolves standard-library packages again. The importer walked `$GOROOT/src/pkg`, a directory removed in Go 1.4 (the standard library has lived under `$GOROOT/src` since then), so `std` silently returned only `cmd/*` packages. The walk now targets `$GOROOT/src`.
- Coverage resolution (`Profile.IsCovered`, `PerTestProfile.CoveringTests`) is now deterministic. It previously matched an absolute file path against module-relative keys with a path-suffix test while iterating a Go map, so when one file path was a suffix of another (e.g. `foo/bar.go` and `bar.go`) the matching key was chosen at random and the wrong result was cached. The longest — most specific — matching key now wins, and that correct result is cached.
- `gitdiff.IsLineChanged` (the `--git-diff-lines` absolute-path fallback) is now deterministic. It had the same path-suffix map-iteration collision as the coverage resolver: when one relative path was a suffix of another, the matching diff entry was chosen at random, so changed lines could be reported unchanged (mutations wrongly skipped) and vice-versa. The longest — most specific — matching key now wins. The primary `--git-diff-lines` path already used the deterministic `IsRelativeLineChanged` direct lookup.

## [v2.9.1] — 2026-08-27

### Fixed
- Package preparation now batches target directories into one typed package load instead of launching one `go list` process per source file, restoring fast mutation discovery for multi-file packages.

## [v2.9.0] — 2026-08-27

### Changed
- Mutation discovery now indexes annotation, coverage, git-diff, package, and identifier lookups; defers source rendering until a mutant is executed; and reuses scratch storage in high-cardinality mutators.
- Per-test coverage now compiles one covered test binary per package and reuses it for every individual test instead of invoking the Go toolchain for each test.
- Full JSON reports store source text once per file in `sources`; legacy per-mutant source fields are omitted from newly generated reports.
- Agentic report context, CLI target resolution, AST diagnostic printing, and select/error-wrap/composite mutation generation now avoid repeated work and unnecessary allocations.

### Fixed
- Custom `--exec` commands now honor `--exec-timeout` and cancellation.
- Per-test discovery excludes benchmarks, which cannot be selected reliably with the test `-run` filter.

## [v2.8.6] — 2026-08-27

### Changed
- Package parsing no longer loads full syntax and type information for dependencies. Full-tree dry runs complete substantially faster while retaining target-package type information.

## [v2.8.5] — 2026-08-27

### Changed
- `--coverage` with `--timeout-coefficient` now derives its adaptive timeout from the coverage run, avoiding a duplicate clean test run for every target package.

## [v2.8.4] — 2026-08-27

### Fixed
- `numbers/decrementer` now parenthesizes negative integer and float mutations, preventing invalid expressions such as `value--0.5`.

## [v2.8.3] — 2026-08-26

### Fixed
- `--coverage` now skips test execution for mutants on uncovered lines. Previously every mutant ran `go test` (or `--exec`) before the coverage check, so uncovered mutants paid the full suite cost and then were discarded.

## [v2.8.2] — 2026-08-20

### Fixed
- Agentic JSON report generation no longer panics when an escaped mutant's start line falls outside its captured source text (`extractContextLines` slice bounds).

## [v2.8.1] — 2026-08-05

### Fixed
- `--test-flags` now reaches the initial `--coverage` profile collection step (`runCoverageProfile`). Previously `-short` and similar flags were forwarded to per-test profiling and per-mutant runs but omitted from coverage collection, so failing non-short tests could leave an empty profile and mark all mutants NOT COVERED.

### Changed
- Shipping step 10 now requires a push-access check on `jonbaldie/go-mutesting` before attempting the downstream sync; skip the sync and note it when push is unavailable.

---

## [v2.8.0] — 2026-08-03

### Changed
- Upgraded module to `go 1.26.5`, clearing GO-2026-5856 / CVE-2026-42505 (`crypto/tls`), GO-2026-5039 / CVE-2026-42507 (`net/textproto`), GO-2026-5037 / CVE-2026-27145 (`crypto/x509`), GO-2026-5038 / CVE-2026-42504 (`mime`), and GO-2026-4970 / CVE-2026-39822 (`os`).

---

## [v2.7.7] — 2026-07-13

### Changed
- Mutation CI now tests only lines changed by a pull request, while retaining the full-tree gate for code-related pushes to `main`. Pull requests with no mutable changes pass without running mutants.

---

## [v2.7.6] — 2026-07-13

### Added
- Added committed Serena project configuration and onboarding memories for symbol-aware navigation, project conventions, common commands, and completion checks. Expanded the agent instructions with skill-use rules and the required downstream `jonbaldie/go-mutesting` sync step.
- Vendored 21 engineering/productivity agent skills from [mattpocock/skills](https://github.com/mattpocock/skills) (MIT license) under `.claude/skills/`, with attribution in `.claude/skills/THIRD-PARTY-NOTICES.md`. Configured the `triage` skill's issue-tracker and label vocabulary for this repo in `docs/agents/`, documented in `CLAUDE.md` under a new "Agent skills" section.
- Committed git hook scripts under `githooks/` (`pre-commit`, `pre-push`) that mirror the checks in `.github/workflows/`: `pre-commit` runs the fast whole-tree checks (gofmt, go vet, gocyclo, ineffassign, messgo, build, unit tests), hard-failing on any finding or missing tool, while `pre-push` runs mutation testing scoped to the diff against `origin/main` via `--git-diff-lines`. Not activated on clone — opt in with `git config core.hooksPath githooks`. Documented under a new "Definition of Ready" section in `CLAUDE.md`.

### Changed
- Reduced the `mutationRun` struct's CouplingBetweenObjects (CBO) metric from 13 to 12 types by threading the `gitdiff.ChangedLines` parameter through the call chain instead of storing it as a field. This passes the messgo CBO quality gate (< 13) without changing external behavior or API surface.
- Extracted the git/write/line-matching helpers in `TestParseChangedLines_StaleBranchExcludesTargetChanges` into top-level test functions, dropping its cyclomatic complexity from 17 to under the goreportcard gocyclo threshold of 15.

### Fixed
- Mutation locations used by reports, coverage, per-test selection, and `--git-diff-lines` now come from the original AST token position instead of the first line changed by `go/printer`. This keeps PR filtering and reported lines accurate for leading comments, multiline syntax, and insertion-style mutators. `statement/remove-self-assign` also anchors its empty replacement at the removed statement so comments remain in place.
- `FindOriginalStartLine` now reports the line after a zero-length original range for pure additions, including line 1 for additions to an empty file. It also validates hunk ranges and body prefixes, returning the fallback line instead of accepting malformed diffs or overflowing `int64` line coordinates.
- Noop-based statement and branch mutators no longer emit invalid Go when removed code declares local variables, uses struct field keys, or contains selectors rooted in calls. Generated references are position-normalized so interior comments stay outside noop assignments, and empty branch bodies are skipped instead of producing identical mutants.
- `TestParseChangedLines_StaleBranchExcludesTargetChanges` now forces its scratch repo's initial branch name (`git init -b main`) instead of relying on the user's `init.defaultBranch` config, which defaults to `master` in many environments.
- Fixed `gofmt -s` findings (redundant blank lines, misaligned struct tags) in `cmd/mutago/main_test.go`, `internal/coverage/coverage_test.go`, `internal/engine/engine.go`, and `internal/models/report.go`.

---

## [v2.7.5] — 2026-06-16

### Fixed
- `--git-diff-lines` now diffs against the **merge-base** of the diff base and the current branch instead of the tip of the base branch. Previously, when a feature branch was behind its target, a plain two-dot `git diff <base>` attributed commits that had landed on the base after the branch point to the feature branch, so mutago mutated lines the developer never touched. The filter now matches exactly what the pull request shows, while still including uncommitted working-tree changes.

---

## [v2.7.4] — 2026-06-10

### Changed
- Bumped the `messgo` CI quality gate from `v0.1.1` to `v0.1.9`. The newer release was verified locally with the workflow's `go,codesize` rules and the LCOM rule; both are clean for production Go code.
---

## [v2.7.3] — 2026-06-09

### Fixed
- `statement/remove` (and the other noop-based mutators) no longer mangle a comment that sits directly above the mutated code. The synthesized noop (`_, _ = a, b`) carried no source position, so `go/printer` floated the leading comment into the middle of the assignment (e.g. `_, _ =\n// comment\na, b`) and the resulting diff's first hunk line pointed at the comment instead of the code. The noop is now anchored at the original line of code, so the comment stays above it and the diff reports the correct line. For branch mutators the anchor descends into the replaced block so the noop still renders on the code line rather than at the opening brace.
- `FindOriginalStartLine` (`internal/parser`) now walks the first hunk body to find the first changed line instead of assuming a fixed three lines of context (`header + 3`). The old heuristic reported the wrong line whenever a hunk carried fewer than three context lines — for example a change near the top of a function, or one preceded by a comment.

### Changed
- Renamed the diff fuzz target `FuzzParseDiffOutput` to `FuzzFindOriginalStartLine` and removed the now-unused `ParseDiffOutput` helper, which the new line-walking logic replaces.

---

## [v2.7.2] — 2026-06-05

### Added
- Coverage-guided fuzz tests (`FuzzParse`, `FuzzParseDiffOutput`, `FuzzParseProfile`, `FuzzMutantID`, `FuzzLoad`) with seed corpora for the input-parsing surface in `internal/gitdiff`, `internal/parser`, `internal/coverage`, and `internal/baseline`, plus a saved regression seed for the overflow above.
- [messgo](https://github.com/quality-gates/messgo) (a PHPMD-style mess detector for Go) as a CI quality gate. A new `messgo` workflow runs the recommended `go,codesize` rulesets over the source with `--ignore-tests` (test fixtures excluded) and fails the build on any violation.

### Changed
- Refactored the codebase to pass the new messgo gate without lowering any threshold. High-complexity functions were split into focused helpers, `else` branches were flattened into early returns, the long `mutate` / `processMutationFile` / `mutateAllPackages` parameter lists were grouped into `mutationRun` and `fileContext` types, and the not-covered branch of `recordMutantResult` was lifted into its own helper to drop a boolean flag argument. Behaviour is unchanged; all tests and the self-mutation quality gates (MSI ≥ 75%, covered-code MSI ≥ 80%) still pass.

### Fixed
- The `--git-diff-lines` hunk-header parser (`internal/gitdiff`) no longer ignores `strconv.Atoi` errors when reading a hunk's start line and count. An out-of-range numeric field (more digits than fit in an `int64`) previously made `Atoi` return `MaxInt64` while the error was discarded; the subsequent `Start + count - 1` then overflowed to a negative number, producing an inverted `LineRange` that silently corrupted the diff-line filter. Malformed or out-of-range hunk headers are now skipped cleanly. Found by coverage-guided fuzzing.

---

## [v2.7.1] — 2026-06-02

### Changed
- Per-mutant console output now uses mutation-testing terminology instead of test-runner terminology. A caught mutant is labelled `KILLED` (was `PASS`) and a surviving one is labelled `ESCAPED` (was `FAIL`). The old `PASS`/`FAIL` wording was confusing: `PASS` looked like a good result for the line it sat on, when it actually meant the mutation had been killed, and `FAIL` meant the mutation escaped. The labels now match the wording already used in the summary line and the `KILLED`/`ESCAPED` colour coding (green/red) is unchanged. The same relabelling is applied to the `--exec` script comments and the documented example output.

---

## [v2.7.0] — 2026-05-31

### Added
- Three Go-idiomatic mutators aimed at the kinds of subtly-untested code that machine-generated Go tends to produce:
  - `composite/field-clear` drops one keyed field from a struct, map, or keyed array/slice literal, leaving it at its zero value. It targets fields set to a meaningful value that no test asserts — e.g. a fully-populated config or options struct where only a couple of fields matter to the suite. Fields already at a zero value (`0`, `""`, `false`, `nil`) and positional elements are skipped to avoid no-op mutations.
  - `expression/errorf-wrap` downgrades the error-wrapping verb in `Errorf`-style calls from `%w` to `%v`. The message is byte-for-byte identical, but the returned error no longer wraps its cause, so `errors.Is` / `errors.As` stop matching. It finds error wrapping that no test ever unwraps.
  - `expression/recover-clear` neutralises a `recover()` call by rewriting it to `any(nil)`, so the recovered value is always nil and a panic propagates instead of being recovered. It finds deferred recovery blocks that no test exercises.
- The self-mutation quality gate (`mutation.yml`) now also covers the new `mutator/composite` package.

---

## [v2.6.16] — 2026-05-29

### Fixed
- The `cmd/mutago` config integration tests no longer fail on a fresh checkout. Their fixture files (`testdata/configs/*.yml.test`) matched the `*.test` `.gitignore` rule (intended for compiled Go test binaries) and were silently dropped from the initial commit, so a clean clone had a red test suite. The fixtures are now committed and a `.gitignore` negation keeps them tracked.

---

## [v2.6.15] — 2026-05-26

### Fixed
- Worker goroutines no longer crash with a raw Go stack trace when `--exec` is given a bad path or encounters an I/O error; the error is now printed cleanly to stderr and the mutant is recorded as errored.
- Diff output is now printed under the report mutex, eliminating interleaved diff/PASS/FAIL lines when running with multiple workers.
- `--dry-run` output now notes that the count is an upper bound (identical mutations across files are deduplicated in a real run); the `--dry-run` help text says the same.
- README blacklist section corrected: checksums are only printed with `--debug`, not during a normal run.
- README `--exec` example path no longer contains a spurious `/v2/` segment that caused a not-found panic.
- Dead struct fields `TimeOutCount`, `MutationCodeCoverage`, and `Timeouted` (which were never populated) removed from `Stats` and `Report`; the README no longer documents them as meaningful.
- `--logger-agentic-json` now writes `msi` in the same 0–1 ratio scale as `--logger-summary-json`, eliminating the prior inconsistency where agentic JSON used 0–100.
- Skipped mutants (mutations that did not compile) are now tracked in `Report.Skipped` and included in the per-mutator breakdown table, making the breakdown consistent with the headline MSI.

---

## [v2.6.14] — 2026-05-26

### Fixed
- `arithmetic/bitwise` mutator no longer produces `INTERNAL ERROR … expected ')', found '|'` when run against packages that contain generics type union constraints (e.g. `type T interface { *A | *B | *C }`). The `|` in such constraints is a type-level operator and is now correctly skipped.

---

## [v2.6.13] — 2026-05-21

### Added
- `.github/workflows/goreportcard.yml`: CI gate that enforces A+ grade (>90%) using goreportcard's exact weights from source — gofmt (0.30), go vet (0.30), gocyclo (0.10), license (0.05), ineffassign (0.10).
- Two `BuildPerTestProfile` tests targeting previously escaped mutants; covered-code MSI on `internal/coverage` rises from 81.76% to 89.19%.

### Fixed
- Typo: `duting` → `during` in `internal/annotation/regex.go`.

### Changed
- All functions brought to cyclomatic complexity ≤15: helpers extracted in `cmd/mutago/main.go`, `internal/coverage`, `internal/importing`, and `mutator/statement`.
- `gofmt -s` applied to all source and testdata files.

[v2.6.13]: https://github.com/quality-gates/mutago/compare/v2.6.12...v2.6.13

---

## [v2.6.12] — 2026-05-20

### Fixed
- `concurrency/goroutine-remove`, `select/case-remove`, and `select/default-remove` were registered with underscores but documented with hyphens. `--disable concurrency/goroutine-remove` (as the docs instructed) silently did nothing. All three names now use hyphens consistently. **Breaking for anyone who referenced the old underscore names directly in `--disable` flags or `disable_mutators` config.**
- `--run-mutant-id` no longer prints a misleading "mutation score is 0.00%" summary line when run in single-mutant debug mode.

### Changed
- CI example workflows in README and `docs/ci.md` updated from `actions/checkout@v4` / `actions/setup-go@v5` to `@v6`.
- `docs/install.md` Go requirement updated from 1.25 to 1.26.
- `docs/json-outputs.md`: `context_start_line` and `reminder` fields added to the agentic JSON schema table; MSI scale difference (0–1 in summary JSON vs 0–100 in agentic JSON) called out explicitly.
- `docs/cli.md` and `docs/config.md`: added shell-quoting note for wildcard patterns (`--disable 'arithmetic/*'`).

---

## [v2.6.11] — 2026-05-20

### Added
- `.github/dependabot.yml`: weekly grouped Dependabot PRs for Go modules and GitHub Actions.
- `.github/workflows/security.yml`: `govulncheck` runs on push/PR and weekly Monday cron via `golang/govulncheck-action`; now fully enforcing (no `|| true`).

### Changed
- Upgraded module to `go 1.26.3`, clearing GO-2026-4980 and GO-2026-4982 (XSS in `html/template`).
- Moved vulnerability scanning out of `mutation.yml` into dedicated `security.yml`.
- Updated all GitHub Action pins from v4/v5 to current v6 SHAs.

---

## [v2.6.10] — 2026-05-20

### Performance
- `packages.Load` is now cached per directory in `ParseAndTypeCheckFile`. For a package with N files, the type-checker runs once instead of N times — reducing dry-run time by 66% (4.8 s → 1.6 s for a 4-package run) and overall user CPU by ~31%.
- `format.Source` on the original file is now computed once per source file in `mutate()` and passed pre-formatted into `saveAST`, eliminating a redundant `gofmt` call for every mutation. The improvement scales with worker count: ~7.6% wall-time reduction with default workers, ~4.3% with `--workers 1`.

### Fixed
- Integration tests now call `parser.ClearPackageCache()` between runs to prevent a stale cached AST from leaking into subsequent tests when the `--exec` script writes to the original file on disk.

---

## [v2.6.9] — 2026-05-20

### Added
- `conditional/bool-literal`, `conditional/not`, `expression/string-literal`, and `statement/defer-remove` mutators documented in README and docs site (were present in code since v2.6.7 but missing from docs).
- `arithmetic/assign_invert` table completed with six bitwise compound assignments (`&=`, `|=`, `^=`, `<<=`, `>>=`, `&^=`).
- `ignore_source_lines` config key documented in README and docs/config.md.
- `--logger-gitlab`, `--noop`, `--fail-on-escaped`, `--run-mutant-id`, `--timeout-coefficient` added to README features table and docs/cli.md.
- Full documentation link (`https://quality-gates.github.io/mutago/`) added to README.
- Example YAML config file added to README.

### Fixed
- Removed dead content: linked-list `removeNode` example (linked to inactive `avito-tech/container` repo) and Tavor framework reference.
- Corrected avito-tech description: inactive since late 2025, not an active alternative.
- Typos: `origianl`, `generate`/`generates`, `possible`/`possibly`, `Negotiation`/`Negation` (×4).
- Non-native phrasing inherited from upstream forks; broken `#this-fork` and `#expression-mutators` anchors.
- ToC entry "Other mutation testing projects and their flaws" now matches the actual heading.

[v2.6.9]: https://github.com/quality-gates/mutago/releases/tag/v2.6.9

---

## [v2.6.8] — 2026-05-19

### Added
- Registration assertions added to all mutator test files; every mutator's `init()` registration is now directly tested.
- `loop/condition` testdata extended with a `!=` operator loop, killing an escaped mutation where the operator assignment was a no-op.
- `statement/return` tests extended: pointer/slice, imported struct, already-zero, and `unsafe.Pointer` return types now covered by golden-file tests.
- `internal/coverage` tests strengthened: zero-line and negative-line guard, workers-normalisation (`workers=0→1`), and data-presence assertions for `BuildPerTestProfile`. All target files now above 80% covered MSI.
- CLAUDE.md convention: edit files one at a time using Read then Edit; no bulk scripts.

[v2.6.8]: https://github.com/quality-gates/mutago/releases/tag/v2.6.8

---

## [v2.6.7] — 2026-05-19

### Added
- `conditional/bool-literal` mutator: swaps `true`↔`false` in assignments and function call arguments.
- `conditional/not` mutator: removes the `!` operator from negated conditions in `if`, `for`, and `&&`/`||` operands.
- `expression/string-literal` mutator: replaces non-empty string literals in `==`/`!=` comparisons with `""`.
- `statement/defer-remove` mutator: turns `defer f()` into an immediate call, testing whether deferred execution timing matters. Covers `defer` inside `select` case branches.
- `arithmetic/assign_invert` expanded to cover bitwise compound assignments (`&=`, `|=`, `^=`, `<<=`, `>>=`, `&^=`).
- `--logger-gitlab` flag: emits a GitLab Code Quality artifact JSON (`mutago-gitlab.json`).
- `--timeout-coefficient` flag: scales per-mutation timeout by a multiplier of the baseline test-suite run time.
- `--run-mutant-id` flag: runs only the mutant with a given stable ID (copy the `id` field from `mutago-agentic.json`).
- `ignore_source_lines` config key: list of regexes; mutations on matching source lines are suppressed.
- `SourceLineRegexFilter` in `internal/filter`: programmatic filter for skipping mutations on regex-matched lines.
- New tests for `internal/coverage` (`CountTests`, `BuildPerTestProfile`) and `internal/filter` (`SourceLineRegexFilter`, `ShouldSkip`), raising quality-gate MSI to 77.75% / 83.78% covered.

### Fixed
- `statement/return` mutator now zeroes struct-typed return values using an empty composite literal (`T{}`).
- Guard conditions in `expression/context-nil`, `expression/string-literal`, and `statement/remove` refactored from `==` string comparisons to `switch`, eliminating equivalent mutations.
- GitLab report fingerprint now uses the stable `baseline.MutantID` hash, preventing deduplication of distinct mutations on the same line.

---

## [v2.6.6] — 2026-05-19

### Added
- `--dry-run` now prints per-mutator counts as a summary table before the grand total.
- `--per-test` startup message: prints the package name and test count before building the per-test coverage map.
- Agentic JSON `context_start_line` field: anchors `context_lines[0]` to a 1-based source line so LLMs can navigate without guessing.

### Fixed
- `--git-diff-base` now auto-detects the default branch via `git symbolic-ref origin/HEAD`; falls back to `master`.
- Agentic JSON `description` for simple one-line mutations now shows the exact change (e.g. `` `return a, b` → `return a, nil` ``).
- `--quiet` help text now mentions `--no-diffs`.

[v2.6.6]: https://github.com/quality-gates/mutago/releases/tag/v2.6.6

---

## [v2.6.5] — 2026-05-19

### Fixed
- `silent_mode: true` now prints only the final summary line; previously it suppressed the summary as well.
- `--logger-agentic-json` descriptions and kill hints were missing for 14 mutators; all 27 current mutators are now covered.
- `statement/remove` no longer generates false escapes on blank-assign statements (`_, _ = a, b`).
- `.gitignore` extended to cover `mutago-report.html`, `mutago-summary.json`, and `mutago-agentic.json`.

[v2.6.5]: https://github.com/quality-gates/mutago/releases/tag/v2.6.5

---

## [v2.6.4] — 2026-05-19

### Added
- `disable_mutators` and `enable_mutators` config keys: commit per-mutator control to YAML instead of threading flags through every CLI call. Trailing-`*` wildcards work for whole categories (`arithmetic/*`).
- Config JSON Schema updated for editor autocomplete.

### Fixed
- Panic when `*` was passed as a bare wildcard pattern to `--disable`.

[v2.6.4]: https://github.com/quality-gates/mutago/releases/tag/v2.6.4

---

## [v2.6.3] — 2026-05-19

### Added
- `--dry-run` flag: count mutations without writing files or running tests.
- `--no-diffs` flag: suppress diff output for all results (good for CI pipelines that consume the JSON report).
- `--output-statuses` flag: filter terminal output to specific result types (e.g. `e` for escaped, `ke` for killed + escaped).
- Config JSON Schema at `schema/config-schema.json`; add a comment to your config file for editor validation and autocomplete.

### Fixed
- Diffs for escaped and errored mutants now respect `--output-statuses`; previously they leaked through when other statuses were suppressed.

[v2.6.3]: https://github.com/quality-gates/mutago/releases/tag/v2.6.3

---

## [v2.6.2] — 2026-05-18

### Added
- `--per-test` flag: builds a per-test coverage map and runs only the tests that cover each mutation.
- `--test-flags` flag: passes extra flags to every `go test` call (e.g. `--test-flags=-short`).

### Fixed
- `--per-test` worker used `return` instead of `continue` on parse errors, causing a deadlock with one worker when any test binary failed to compile.
- `--test-flags` values were not forwarded to the per-test profile-building phase, causing inconsistent behaviour.
- `--per-test` help text incorrectly stated it requires `--coverage`.

[v2.6.2]: https://github.com/quality-gates/mutago/releases/tag/v2.6.2

---

## [v2.6.1] — 2026-05-18

### Added
- `numbers/float-negate` mutator: replaces non-zero float literals with `0.0`.
- `arithmetic/negate` mutator: inverts unary negation (`-x → +x`), closing the gap with gremlins' INVERT_NEGATIVES.
- `statement/remove-self-assign` mutator: removes self-assignment statements (`a = a`), closing the gap with gremlins' REMOVE_SELF_ASSIGNMENTS.
- `expression/context-nil` mutator: replaces `context.Context` arguments at call sites with `nil`.
- `expression/error-guard` mutator: replaces `if err != nil` with `if false` and `if err == nil` with `if true`.
- Public mutator extension API: `mutator.Register` / `mutator.New` so third-party packages can add custom operators without forking.
- MkDocs documentation site (Install, Quick Start, CLI reference, per-mutator pages, CI integration guide, JSON output schemas). Deployed to GitHub Pages.
- This CHANGELOG.

[v2.6.1]: https://github.com/quality-gates/mutago/releases/tag/v2.6.1

---

## [v2.6.0] — 2026-05-17

### Added
- `statement/return` mutator: replaces return values with the zero value for their type (`false`, `0`, `""`, `nil`). Uses `go/types` for type resolution. Kills 91% of its own mutants on first run.
- Copyright 2026 Jonathan Baldie to LICENSE.

### Fixed
- Progress goroutine is now joined (via `sync.WaitGroup`) before the summary line prints, eliminating a race on terminals.
- Config file parsing now rejects unknown YAML keys (`KnownFields(true)`) instead of silently ignoring them.
- `internal/parser`: migrated `ParseAndTypeCheckFile` from the deprecated `golang.org/x/tools/go/loader` to `golang.org/x/tools/go/packages`. Build-constrained files (e.g. testdata fixtures) fall back to direct parsing via `go/types.Config`.
- Vulnerability scanning via `govulncheck` added to CI (advisory-only until go1.26.3 releases).

[v2.6.0]: https://github.com/quality-gates/mutago/releases/tag/v2.6.0

---

## [v2.5.2] — 2026-05-17

### Fixed
- Updated module import paths to use `/v2` suffix consistently.
- `govulncheck` step made advisory-only in CI (`|| true`) to avoid blocking on unfixable CVEs in go1.25.x.
- Five bughunting fixes: exec path splitting (`strings.Fields`), covered-MSI no-coverage sentinel, JSON report conditional, `--quiet` suppressing NOT COVERED lines, progress goroutine race.

[v2.5.2]: https://github.com/quality-gates/mutago/releases/tag/v2.5.2

---

## [v2.5.1] — 2026-05-17

### Fixed
- CI workflow package paths updated to use `/v2` module suffix.

[v2.5.1]: https://github.com/quality-gates/mutago/releases/tag/v2.5.1

---

## [v2.5.0] — 2026-05-17

### Added
- Live progress display on terminals (shows running kill/escape/skip counts at 200 ms intervals; suppressed in verbose/debug/silent mode).
- `--baseline` / `--update-baseline` flags: track known-surviving mutants in a file; CI only fails on *new* regressions.
- `--logger-agentic-json`: writes `mutago-agentic.json` with enriched survived-mutant data designed for LLM consumption.

[v2.5.0]: https://github.com/quality-gates/mutago/releases/tag/v2.5.0

---

## [v2.4.3] — 2026-05-17

### Added
- Parallel mutation execution via `go test -overlay` (all CPUs by default, configurable with `--workers`).
- `--noop` pre-flight check: runs the test suite once without mutations; exits with an error if it already fails.
- `--logger-summary-json`: writes compact stats JSON to `mutago-summary.json`.
- `select/case-remove` and `select/default-remove` mutators (Go-specific channel select mutations).
- `concurrency/goroutine-remove` mutator (removes the `go` keyword from goroutine calls).

### Fixed
- `saveAST` errors now tracked in stats instead of silently dropped.
- Git diff line calculation uses the first hunk line for multi-hunk diffs.

[v2.4.3]: https://github.com/quality-gates/mutago/releases/tag/v2.4.3

---

## [v2.4.2] — 2026-05-17

### Fixed
- Internal test and documentation fixes; no behaviour change.

[v2.4.2]: https://github.com/quality-gates/mutago/releases/tag/v2.4.2

---

## [v2.4.1] — 2026-05-17

### Added
- `conditional/negated` mutator.
- `--quiet` flag: suppresses killed/skipped output, shows only escaped mutants and the final summary.
- `--fail-on-escaped`: exits with code 4 if any mutant survives, without requiring `--min-msi`.
- Vulnerability scan via `govulncheck` wired into CI.

[v2.4.1]: https://github.com/quality-gates/mutago/releases/tag/v2.4.1

---

## [v2.4.0] — 2026-05-17

### Changed
- Module path renamed from `github.com/avito-tech/mutago` to `github.com/quality-gates/mutago/v2`.

[v2.4.0]: https://github.com/quality-gates/mutago/releases/tag/v2.4.0

---

[Unreleased]: https://github.com/quality-gates/mutago/compare/v2.10.49...HEAD
[v2.10.49]: https://github.com/quality-gates/mutago/compare/v2.10.48...v2.10.49
[v2.10.48]: https://github.com/quality-gates/mutago/compare/v2.10.47...v2.10.48
[v2.10.47]: https://github.com/quality-gates/mutago/compare/v2.10.46...v2.10.47
[v2.10.46]: https://github.com/quality-gates/mutago/compare/v2.10.45...v2.10.46
[v2.10.45]: https://github.com/quality-gates/mutago/compare/v2.10.44...v2.10.45
[v2.10.44]: https://github.com/quality-gates/mutago/compare/v2.10.43...v2.10.44
[v2.10.43]: https://github.com/quality-gates/mutago/compare/v2.10.42...v2.10.43
[v2.10.42]: https://github.com/quality-gates/mutago/compare/v2.10.41...v2.10.42
[v2.10.41]: https://github.com/quality-gates/mutago/compare/v2.10.40...v2.10.41
[v2.10.40]: https://github.com/quality-gates/mutago/compare/v2.10.39...v2.10.40
[v2.10.39]: https://github.com/quality-gates/mutago/compare/v2.10.38...v2.10.39
[v2.10.38]: https://github.com/quality-gates/mutago/compare/v2.10.37...v2.10.38
[v2.10.37]: https://github.com/quality-gates/mutago/compare/v2.10.36...v2.10.37
[v2.10.36]: https://github.com/quality-gates/mutago/compare/v2.10.35...v2.10.36
[v2.10.35]: https://github.com/quality-gates/mutago/compare/v2.10.34...v2.10.35
[v2.10.34]: https://github.com/quality-gates/mutago/compare/v2.10.33...v2.10.34
[v2.10.33]: https://github.com/quality-gates/mutago/compare/v2.10.32...v2.10.33
[v2.10.32]: https://github.com/quality-gates/mutago/compare/v2.10.31...v2.10.32
[v2.10.31]: https://github.com/quality-gates/mutago/compare/v2.10.30...v2.10.31
[v2.10.30]: https://github.com/quality-gates/mutago/compare/v2.10.29...v2.10.30
[v2.10.29]: https://github.com/quality-gates/mutago/compare/v2.10.28...v2.10.29
[v2.10.28]: https://github.com/quality-gates/mutago/compare/v2.10.27...v2.10.28
[v2.10.27]: https://github.com/quality-gates/mutago/compare/v2.10.26...v2.10.27
[v2.10.26]: https://github.com/quality-gates/mutago/compare/v2.10.25...v2.10.26
[v2.10.25]: https://github.com/quality-gates/mutago/compare/v2.10.24...v2.10.25
[v2.10.24]: https://github.com/quality-gates/mutago/compare/v2.10.23...v2.10.24
[v2.10.23]: https://github.com/quality-gates/mutago/compare/v2.10.22...v2.10.23
[v2.10.22]: https://github.com/quality-gates/mutago/compare/v2.10.21...v2.10.22
[v2.10.21]: https://github.com/quality-gates/mutago/compare/v2.10.20...v2.10.21
[v2.10.20]: https://github.com/quality-gates/mutago/compare/v2.10.19...v2.10.20
[v2.10.19]: https://github.com/quality-gates/mutago/compare/v2.10.18...v2.10.19
[v2.10.18]: https://github.com/quality-gates/mutago/compare/v2.10.17...v2.10.18
[v2.10.17]: https://github.com/quality-gates/mutago/compare/v2.10.16...v2.10.17
[v2.6.7]: https://github.com/quality-gates/mutago/releases/tag/v2.6.7
[v2.6.10]: https://github.com/quality-gates/mutago/compare/v2.6.9...v2.6.10
[v2.6.11]: https://github.com/quality-gates/mutago/compare/v2.6.10...v2.6.11
[v2.6.12]: https://github.com/quality-gates/mutago/compare/v2.6.11...v2.6.12
[v2.6.13]: https://github.com/quality-gates/mutago/compare/v2.6.12...v2.6.13
[v2.6.14]: https://github.com/quality-gates/mutago/compare/v2.6.13...v2.6.14
[v2.6.15]: https://github.com/quality-gates/mutago/compare/v2.6.14...v2.6.15
[v2.6.16]: https://github.com/quality-gates/mutago/compare/v2.6.15...v2.6.16
[v2.7.0]: https://github.com/quality-gates/mutago/compare/v2.6.16...v2.7.0
[v2.7.1]: https://github.com/quality-gates/mutago/compare/v2.7.0...v2.7.1
[v2.7.2]: https://github.com/quality-gates/mutago/compare/v2.7.1...v2.7.2
[v2.7.3]: https://github.com/quality-gates/mutago/compare/v2.7.2...v2.7.3
[v2.7.4]: https://github.com/quality-gates/mutago/compare/v2.7.3...v2.7.4
[v2.7.5]: https://github.com/quality-gates/mutago/compare/v2.7.4...v2.7.5
[v2.7.6]: https://github.com/quality-gates/mutago/compare/v2.7.5...v2.7.6
[v2.7.7]: https://github.com/quality-gates/mutago/compare/v2.7.6...v2.7.7
[v2.8.0]: https://github.com/quality-gates/mutago/compare/v2.7.7...v2.8.0
[v2.8.1]: https://github.com/quality-gates/mutago/compare/v2.8.0...v2.8.1
[v2.8.2]: https://github.com/quality-gates/mutago/compare/v2.8.1...v2.8.2
[v2.8.3]: https://github.com/quality-gates/mutago/compare/v2.8.2...v2.8.3
[v2.8.4]: https://github.com/quality-gates/mutago/compare/v2.8.3...v2.8.4
[v2.8.5]: https://github.com/quality-gates/mutago/compare/v2.8.4...v2.8.5
[v2.8.6]: https://github.com/quality-gates/mutago/compare/v2.8.5...v2.8.6
[v2.9.0]: https://github.com/quality-gates/mutago/compare/v2.8.6...v2.9.0
[v2.9.1]: https://github.com/quality-gates/mutago/compare/v2.9.0...v2.9.1
[v2.9.2]: https://github.com/quality-gates/mutago/compare/v2.9.1...v2.9.2
[v2.9.3]: https://github.com/quality-gates/mutago/compare/v2.9.2...v2.9.3
[v2.9.4]: https://github.com/quality-gates/mutago/compare/v2.9.3...v2.9.4
[v2.9.5]: https://github.com/quality-gates/mutago/compare/v2.9.4...v2.9.5
[v2.10.0]: https://github.com/quality-gates/mutago/compare/v2.9.5...v2.10.0
[v2.10.1]: https://github.com/quality-gates/mutago/compare/v2.10.0...v2.10.1
[v2.10.2]: https://github.com/quality-gates/mutago/compare/v2.10.1...v2.10.2
[v2.10.3]: https://github.com/quality-gates/mutago/compare/v2.10.2...v2.10.3
[v2.10.5]: https://github.com/quality-gates/mutago/compare/v2.10.4...v2.10.5
[v2.10.4]: https://github.com/quality-gates/mutago/compare/v2.10.3...v2.10.4
[v2.10.7]: https://github.com/quality-gates/mutago/compare/v2.10.5...v2.10.7
[v2.10.8]: https://github.com/quality-gates/mutago/compare/v2.10.7...v2.10.8
[v2.10.10]: https://github.com/quality-gates/mutago/compare/v2.10.8...v2.10.10
[v2.10.11]: https://github.com/quality-gates/mutago/compare/v2.10.10...v2.10.11
[v2.10.14]: https://github.com/quality-gates/mutago/compare/v2.10.12...v2.10.14
[v2.10.15]: https://github.com/quality-gates/mutago/compare/v2.10.14...v2.10.15
[v2.10.16]: https://github.com/quality-gates/mutago/compare/v2.10.15...v2.10.16
[v2.10.12]: https://github.com/quality-gates/mutago/compare/v2.10.11...v2.10.12
