# mutago

Mutation testing for Go. Applies code mutations and checks whether tests catch them.

## Build & test

For a standalone checkout, follow the [Docker setup](README.md#development-checks).
Run the default suite in the image or mount a full clone for Git checks.
The image sets `GOMAXPROCS=1` and includes the tools for the hooks and
the verification scripts under `.agents/skills/`.

```bash
go build ./cmd/mutago
go test ./...
```

All packages pass. `internal/importing` and `internal/parser` were once broken in module mode but are fixed; do not skip them.

## Key packages

| Package | What it does |
| :--- | :--- |
| `cmd/mutago/` | Binary entrypoint; all flag wiring and orchestration |
| `mutator/` | Mutator implementations (arithmetic, branch, composite, concurrency, conditional, expression, loop, numbers, select, statement) |
| `internal/models/` | `Report`, `Stats`, `Mutant` types; MSI and quality gate logic |
| `internal/gitdiff/` | Git diff line filter for `--git-diff-lines` |
| `internal/filter/` | Annotation and skip filters |
| `internal/coverage/` | Coverage profile parsing (`--coverage`) and per-test coverage map (`--per-test`) |
| `internal/parser/` | Package loading and the AST cache (`ClearPackageCache`) |
| `internal/annotation/` | Comment-directive filters (block, chain, function, line, regex) |
| `internal/reportmaker/` | JSON / HTML / agentic report generation |

## Self-mutation and quality gates

**Before committing, run the changed-code gate:**

```bash
GOMAXPROCS=1 ./scripts/check-change.sh
```

[`scripts/check-change.sh`](scripts/check-change.sh) owns the package list, timeout,
and MSI thresholds. It builds mutago and checks changed lines against `origin/main`.
Stage new Go files before running it. Pass another base ref as its argument when needed. Pre-push and PR CI use this same
gate; main CI passes `--full` to check the full tree. Exit 4 means a quality-gate
failure; other nonzero exits are tool errors.

The script deletes its temporary binary, configuration, and private Go cache on
exit. To reuse compiled code across tests and hooks, set `GOCACHE` to a cache you
own and delete it at the end of the session. The script leaves that cache intact.

### Resource-safe mutation runs

Fleet runs many repositories concurrently on an 8-core macOS host. For every local mutation run, set `GOMAXPROCS=1`, pass `--workers=1`, and set a finite `--exec-timeout`. When you use a development container, add CPU and memory caps such as `--cpus=2 --memory=2g` before the image name.

## Definition of Ready

This repo ships committed git hook scripts under `githooks/` that mirror the CI checks
in `.github/workflows/` (see `githooks/pre-commit` and `githooks/pre-push` for exactly
which checks map to which workflow). They are **not** activated on clone. As a one-time
opt-in per local clone, run:

```bash
git config core.hooksPath githooks
```

`pre-commit` runs the fast, whole-tree, deterministic checks (gofmt, go vet, gocyclo,
ineffassign, messgo, build, unit tests) and hard-fails on any finding or missing tool.
`pre-push` mirrors the pull-request mutation gate, scoped to the diff against
`origin/main` via `--git-diff-lines`. CI retains a full-tree mutation gate for
code-related pushes to `main`. Vulnerability scanning (`security.yml`) depends on external
advisory feeds and stays CI-only; it is not mirrored locally.

## Shipping workflow

Follow these steps in order when landing a change:

1. **Build and test locally** — `go build ./...` and `go test ./...`. Restore `example/example.go` after.
2. **Run quality gates** — use `scripts/check-change.sh` as described above. Exit 0 = pass, exit 4 = a quality-gate failure.
3. **Manual smoke test** — build the binary and actually run it against a real package. Check that user-facing output looks right. Do not skip this.
4. **Update docs if needed** — if your change adds, removes, or renames a flag, mutator, or user-facing behavior, update `README.md` and `docs/*.md` to match before committing.
5. **Update CHANGELOG.md** — add an entry under `[Unreleased]` describing what changed (Added / Fixed / Changed). Keep entries concise. When releasing, rename the `[Unreleased]` section to the new version tag and update the comparison URL at the bottom.
6. **Commit and push** — fix forward only. No `--force-push` and no `--amend` on published commits. If a hook or check fails, fix it in a new commit. **The `main` branch has push protection — direct pushes are rejected by GitHub. All changes must land via a PR.**
7. **Watch CI** — wait for the Actions run to go green before merging into main. Run `gh pr checks <number>` to confirm every workflow is passing; do not merge if any is red.
8. **Merge to main** — then push main.
9. **Tag and release** — pick the next semver tag and push it. Do **not** create the GitHub release yourself: the `Release` workflow (`.github/workflows/release.yml`) builds, attaches, and publishes the darwin archives to an immutable release, and a hand-made release blocks that permanently. Wait for the run to finish, confirm the release has `checksums.txt` and both darwin archives, then edit only the release notes: following prior release pages, use a very succinct style and 8th grade English.
10. **Sync jonbaldie/go-mutesting** — first check that you have push access to `jonbaldie/go-mutesting` (for example `gh api repos/jonbaldie/go-mutesting --jq .permissions.push`). If push is false or the check fails, skip this step and note that in your summary; do not attempt a sync PR. Only if you have push access, bring the repo copy (`../../jonbaldie/go-mutesting`) into sync with your change to quality/mutago and follow its own shipping workflow through to completion.

## Conventions

| Rule | Enforcement |
| :--- | :--- |
| Verification guide commit references must survive squash merges. | `python3 scripts/check-verification-refs.py origin/main` and the verification guide references CI job check that each commit is on the target branch. |
| Resolve source-path suffixes consistently across coverage and changed-line filtering. | `internal/sourcepath.LongestSuffixKey` owns the matching rule and is exercised by both packages' collision tests. |

The reference check treats standalone lowercase hexadecimal tokens of 7 to 40 characters in verification guides as commit IDs. Use literal commit IDs for sync points and commands. The check does not resolve symbolic revision expressions.

- Quality gates exit with code 4 (not 1) so CI can distinguish "escaped mutants" from "tool error".
- `--min-msi` / `--min-covered-msi` CLI flags default to `-1` (sentinel for "use config or skip gate"); config zero value means no gate.
- **Edit files one at a time using Read then Edit.** Do not use scripts or string-replacement tools to make the same change across many files at once. Small differences between files (naming conventions, existing imports, extra test functions) mean a bulk approach produces inconsistent output that must be cleaned up manually.

## Testing posture

Integration tests live in `cmd/mutago/main_test.go`. They invoke `mainCmd` directly and capture stdout+stderr.

**Do not assert on hardcoded mutation counts.** Counts change whenever a mutator is added or the example test suite improves. They are implementation details, not public behaviour.

**Assert on behaviour instead:**
- The summary line appears (`"mutation score"` is always in the output for normal runs). Exception: `--run-mutant-id` suppresses the summary line and skips quality gates entirely.
- Exit codes are correct (`returnOk`, `returnMsiThresholdNotMet`, etc.).
- JSON report totals are internally consistent: `TotalMutantsCount == KilledCount + EscapedCount + ErrorCount + SkippedCount + NotCoveredCount`.
- Collection lengths match stat fields: `len(Escaped) == EscapedCount`, `len(Killed) == KilledCount`.
- Each escaped mutant's `ProcessOutput` contains `"ESCAPED"`; each killed one contains `"KILLED"`.
- MSI is in `[0.0, 1.0]`.

**For quality gate tests that must fail**, use a threshold that is permanently out of reach (e.g. `--min-msi 101`) rather than relying on the example package having escaped mutants.

**After running `go test ./cmd/mutago/`**, always run `git restore example/example.go`. The integration tests invoke the mutation binary against the example package and the file is sometimes left with mutations applied.

## Agent skills

Run the bundled verification scripts from a Git checkout. If a guide calls for
`/statechart` and it is unavailable, inspect the TLC result against the local
`.tla` model and `.cfg` file. Trace each failing step through the corresponding
code. Run the guide's real-code probes even when the model passes. For changes
to a covered function, compare it with the guide's sync commit and update the
model and probes before advancing that commit.

### Issue tracker

Issues live as GitHub issues on `quality-gates/mutago`; external PRs are not treated as a triage surface. See `docs/agents/issue-tracker.md`.

### Triage labels

Canonical role names map 1:1 to this repo's label strings (`bug`, `enhancement`, `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context layout — `CONTEXT.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Finally

- If writing production code, then strictly use the /tdd skill
- If attempting to diagnose a bug or issue, then strictly use the /diagnosing-bugs skill
- Use the available Serena tools when appropriate (IDE-like symbol searches, e.g.)
- Be extremely concise in your messages to me
