# Exploratory testing report: CLI, 2026-12-05

## Setup

Built commit `4764f79` on darwin/arm64 with Go 1.26.6. The binary reports `mutago dev`
(known: issue #386). The filed bug was re-verified on remote `origin/main` (`a851196`)
with a freshly built binary ([evidence](evidence/replay-count0-newbase.txt)).
Every run used `--workers=1`, `GOMAXPROCS=1` and `--exec-timeout=20`.
Fixtures, build output, logs, and the replay harness lived in a scratch directory
created with `mktemp -d "$TMPDIR/et.XXXXXX"`; evidence copies are in `evidence/`.
The clean fixture test passed before any mutation run. The fixture began as a
single package with `Add`, `Classify`, and `Pay`, and grew `Double`, `Triple`, and
`Unused` during the journeys; the replay fixture (`evidence/replay-calc.go`) is the
final 5-function version.

Journeys were selected from the README, `docs/cli.md`, and the `--help` surface.
Existing issues were searched before filing; known hazards covered by open/closed
issues #340, #351, #352, #353, #366, #374, and #388 were not re-tested or re-filed.
A prior-rejection search was completed after independent review flagged a 2026-09-12
observation; see [Prior-rejection search](#prior-rejection-search) below.

## Findings

One confirmed bug, filed as [issue #394](https://github.com/quality-gates/mutago/issues/394).

No other confirmed bugs. Two candidates below were checked and rejected with evidence.

## Journeys

### Journey 1 — Record survivors in a baseline, then gate CI on new escapes

Goal: record current escapes, then fail only when a new escape appears.

- [Agentic + summary + GitHub annotations](evidence/j1-agentic.txt): 19 killed, 5 escaped,
  MSI 79.17%. `mutago-summary.json` and `mutago-agentic.json` totals matched the terminal
  summary; five `::warning` lines were emitted, one per escape.
- [GitLab + HTML](evidence/j1-gitlab-html.txt): `mutago-gitlab.json` carried the same five
  escaped mutants with matching fingerprints; the HTML report counted five escapes.
- `--fail-on-escaped` without a baseline [exited 4](evidence/j1-failescaped.txt).
- `--update-baseline` [wrote five survivors and exited 0](evidence/j1-update-baseline.txt);
  a rerun with `--baseline --fail-on-escaped` [exited 0](evidence/j1-baseline-gate.txt).
- After adding `Speed` with boundary-weak tests, the same gate [exited 4 with
  "3 new mutant(s) escaped"](evidence/j1-baseline-new-escape.txt).
- `--min-msi 101` [exited 4](evidence/j1-minmsi101.txt). A missing baseline file was treated
  as empty and [exited 4](evidence/j1-missing-baseline.txt); `--update-baseline` without
  `--baseline` wrote `mutago-baseline.json` and exited 0
  ([evidence](evidence/j1-update-no-baseline.txt)).
- The summary JSON arithmetic checked out: `total == killed + escaped + errored +
  skipped + notCovered`, and `msi == killed / total`
  ([evidence](evidence/j1-summary2.txt)).

Journey state: explored. Baseline gating, report loggers, and exit codes behaved as documented.

### Journey 2 — Limit the run to changed lines for pull requests

Goal: mutate only lines changed since the merge base, and pass cleanly when nothing changed.

- With a new `Double` function uncommitted, `--git-diff-lines --git-diff-base=origin/main`
  mutated only the four mutants on the new lines
  ([evidence](evidence/j2-gitdiff.txt)).
- After pushing, the same command generated zero mutants and exited 0
  ([evidence](evidence/j2-nochanges2.txt)). With `--ignore-msi-with-no-mutations
  --min-msi 80` it also exited 0 ([evidence](evidence/j2-nochanges-ignore2.txt));
  without the ignore flag, `--min-msi 80` on zero mutants exited 4 with
  `MSI 0.00% is below minimum required 80.00%`
  ([evidence](evidence/j2-nochanges-minmsi2.txt)), as the README describes.
- `--dry-run` with `--git-diff-lines` counted only the changed lines
  ([evidence](evidence/j2-dryrun.txt)). `--no-exec` printed one line and exited 0
  ([evidence](evidence/j2-noexec2.txt)); its "just generate the mutations" help wording
  is looser than the actual behavior, but this was already recorded in the 2026-09-10
  round-2 report and in `docs/cli.md`, so it was not re-filed.

The first no-changes attempt used a fixture whose `origin/main` had not been pushed,
so the diff still included the earlier commits. That was a fixture setup error, not a
product failure; pushing and replaying produced the results above.

Journey state: explored. Git-diff scope, zero-mutant gates, dry-run, and no-exec behaved as documented.

### Journey 3 — Tune scope with config, annotations, and test flags

Goal: shrink the run with config and annotations, and check how invalid inputs are handled.

- `disable_mutators` in config reduced the dry-run count from 32 to 15
  ([evidence](evidence/j3-config-dry.txt); [baseline count](evidence/j3-noconfig-dry.txt)).
  `enable_mutators` limited the run to `arithmetic/base` only
  ([evidence](evidence/j3-allow.txt)).
- An unknown mutator and an invalid `ignore_source_lines` regex each printed a warning
  and the run continued ([evidence](evidence/j3-badconfig.txt)), as documented.
- `// mutator-disable-next-line` removed the four mutants on the next line from the
  dry-run count ([evidence](evidence/j3-annotation.txt)).
- `--disable "numbers/*"` dropped the numbers mutators
  ([evidence](evidence/j3-disable-wildcard.txt)). `--match Classify` scoped the run to
  13 mutants ([evidence](evidence/j3-match.txt)). `--output-statuses=k` printed only
  killed lines ([evidence](evidence/j3-output-statuses.txt)).
- `--coverage` marked the 12 mutants in the uncalled `Unused` function as not covered
  and reported covered MSI 79.17% ([evidence](evidence/j3-coverage-unused.txt)).
  `--min-covered-msi` without `--coverage` printed
  "Covered MSI cannot be checked" and exited 4
  ([evidence](evidence/j3-coveredgate-nocov.txt)); with `--coverage` it passed at 1
  ([evidence](evidence/j3-coveredgate-cov.txt)).
- A broken test suite stopped the run at the baseline pre-flight with exit 3
  ([evidence](evidence/j3-brokensuite.txt)); uncompilable source stopped at package
  loading with exit 3 ([evidence](evidence/j3-brokencompile.txt)).
- The blacklist workflow from `--debug` checksums to a filtered run worked end to end
  ([evidence](evidence/j3-debug.txt), [evidence](evidence/j3-blacklist.txt)).
- A subpackage without tests was skipped by default
  ([evidence](evidence/j3-skip-notest.txt)) and included with
  `skip_without_test: false` ([evidence](evidence/j3-noskiptest.txt)).
- `--per-test --coverage` matched the plain coverage result
  ([evidence](evidence/j3-pertest.txt)).
- Unknown flags, missing targets, and unknown `--output-statuses` values did not hang
  or crash ([evidence](evidence/j3-badflag.txt), [evidence](evidence/j3-nonexistent.txt),
  [evidence](evidence/j3-bad-statuses.txt)).

Journey state: explored. Config, annotations, coverage gating, and error handling behaved
as documented; the per-mutator breakdown excluding not-covered mutants matches its
documented "tested mutants only" definition (see rejected candidate below).

## Confirmed bug

**Issue #394.** `--test-flags=-count=0` silently disables all tests.

The normal replay run reported 19 killed, 17 escaped, MSI 52.78%
([evidence](evidence/replay-normal.txt)). The same starting state with
`--test-flags=-count=0` reported 0 killed, 36 escaped, MSI 0%, exit 0, with no warning
([evidence](evidence/replay-count0.txt), replay harness in
[evidence/run.sh](evidence/run.sh)). The space form `--test-flags="-count 0"` behaved
identically ([evidence](evidence/j3-count0-space.txt)). Direct `go test -count=0` prints
`ok ... [no tests to run]` and exits 0, so the baseline pre-flight stays green. With
`--timeout-coefficient=3` the same input is rejected with exit 3
([evidence](evidence/j3-count0-adaptive.txt)), because count validation only runs in
adaptive mode. The doc promise of rejection therefore holds only in that mode.

## Prior-rejection search

The independent review found that the 2026-09-12 pass had already observed the
`-count=0` behaviour and deliberately recorded it as unfiled. The full search was
then completed and is preserved in
[evidence](evidence/prior-rejection-search.txt). Commands and results:

- GitHub open and closed issues for `count` / `test-flag` / `no tests`: no prior
  issue covers `-count=0` (closed hits are word matches in unrelated titles such as
  "counted"). Issue #394 was therefore the first tracker entry for this behaviour.
- All prior exploratory reports in this checkout (`docs/exploratory-testing/`): one
  prior decision found. `docs/exploratory-testing/2026-09-12-cli/README.md`, under
  "Usability observations (not filed)", states: "`--test-flags=-count=0` is rejected
  only with `--timeout-coefficient`; without it, Go runs no tests and every mutant
  escapes (MSI 0%, exit 0). Documented as an adaptive-timeout rule, not a general one."
  That report exists only in this local checkout (zero files under it are tracked on
  `origin/main`), and it linked no GitHub issue for the behaviour.
- Outcome: #394 stays open as the first GitHub issue, now explicitly linked to the
  2026-09-12 observation with a comment, and the expectation is amended to a
  silent-failure/footgun fix (warn or reject in all modes) rather than a strict
  docs-promise violation, since `docs/cli.md` scopes rejection to adaptive mode.
  The prior pass's judgment is preserved rather than silently duplicated.

## Rejected candidates

- **Per-mutator breakdown sums to less than the total under `--coverage`.** The summary
  total includes 12 not-covered mutants while the breakdown shows only killed/escaped/etc.
  The code comment defines the breakdown as "for tested mutants only", so this matches
  the intended definition. Rejected.
- **Summary JSON `coveredCodeMsi` is 0 without `--coverage`.** Already flagged as an
  unresolved observation in the 2026-11-02 report; the console omits the covered line
  in that mode and the covered gate now prints an explicit "cannot be checked" message.
  Not re-filed.
- **Missing-baseline treated as empty, exit 4.** Consistent with treating no known
  survivors as "every escape is new". Not a bug.
- **Invalid `--output-statuses` value prints no mutant lines, exit 0.** Filtering to an
  empty set is consistent with the flag's filter semantics. Not a bug.

## Verification and limits

`go build` of the binary passed ([evidence](evidence/build.txt)). Source hashes showed no
mutation was left in the fixture after the runs; the fixture's content changes during the
pass were the deliberate journey edits, not leftover mutants.

Not explored: Windows behavior, workspaces, custom `--exec` runner scripting (covered in
the 2026-11-02 pass), HTML rendering beyond counts, and `--per-test` with testdata files
(the local checkout predates the #374 fix on `origin/main`). No background process,
browser, or container was started. All temporary files stayed in the scratch directory;
the only deviation risk was `--do-not-remove-tmp-folder`, which was not used.
