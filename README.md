# mutago

Catch weak tests in Go before they calcify: small source changes that should
fail the suite and do not. Mutation testing answers whether the tests would
catch a real bug of that shape — not only whether lines executed.

`mutago` is a local CLI. It mutates Go production source, runs your tests
against each mutant, and reports kills, escapes, and scores. Go 1.26+.
Full documentation: https://quality-gates.github.io/mutago/

## Quick start

```console
go install github.com/quality-gates/mutago/v2/cmd/mutago@latest
mutago ./...
```

That mutates the module and prints each mutant status on stdout. Exit `0` is
clean against any configured gates; non-zero means a gate failed or the tool
or test run failed.

Common next steps:

```console
mutago --coverage ./...
mutago --coverage --min-msi 75 --min-covered-msi 80 ./...
mutago --quiet --coverage --logger-github ./...
```

## Install

```console
# Homebrew (macOS)
brew install quality-gates/tap/mutago

# Go install
go install github.com/quality-gates/mutago/v2/cmd/mutago@latest
mutago --version
```

## Custom mutators

Register your own operators with `mutator.Register`, then blank-import their
package in a full mutago clone and build a custom binary. Copying only
`cmd/mutago/main.go` into another module will not build because it uses internal
packages. See the [custom mutator guide](docs/custom-mutators.md) for a walkthrough.

## Tune the gate

Start without score floors while you learn the escape set. Add coverage so
uncovered lines do not drag the total score, then pin floors the suite can hold:

```console
mutago --coverage --min-msi 75 --min-covered-msi 80 ./...
```

Put the same policy in config when thresholds need to live in the repo. On a
legacy module with accepted survivors, record a baseline and fail only on new
escapes (`--baseline`, `--update-baseline`). Limit a PR to changed lines with
`--git-diff-lines`.

## Suppress one intentional exception

Blacklist known false positives, disable mutators in config, or use source
annotations. Details are in the full guide below (blacklist, annotations,
config file).

## Drop it into CI

```yaml
# GitHub Actions
- uses: actions/setup-go@v6
  with:
    go-version-file: go.mod
- run: go install github.com/quality-gates/mutago/v2/cmd/mutago@latest
- run: mutago --coverage --min-msi 75 --min-covered-msi 80 --logger-github ./...
```

```yaml
# GitLab Code Quality
script: mutago --coverage --logger-gitlab --min-msi 75 ./...
```

## Maintainers

Site docs: https://quality-gates.github.io/mutago/  
Fork lineage: [avito-tech/mutago](https://github.com/avito-tech/mutago) ← [zimmski/go-mutesting](https://github.com/zimmski/go-mutesting).

---

# Full guide

## Features

Beyond finding escaped mutants, mutago can enforce quality gates in CI — failing builds below a mutation score threshold, filtering to changed lines only, and ignoring previously-accepted survivors.

| Feature | Flag |
| :--- | :--- |
| Quality gates — fail CI below a mutation score | `--min-msi`, `--min-covered-msi` |
| Coverage-aware MSI — score covered lines separately | `--coverage` |
| Baseline file — only fail on *new* escapes | `--baseline`, `--update-baseline` |
| Git diff filter — only mutate changed lines in a PR | `--git-diff-lines` |
| Per-test filtering — run only covering tests per mutant | `--per-test` |
| Parallel execution (all CPUs by default) | `--workers N` |
| LLM-ready escaped-mutant report | `--logger-agentic-json` |
| GitHub Actions annotations | `--logger-github` |
| GitLab Code Quality report | `--logger-gitlab` |
| Compact stats JSON for badges/dashboards | `--logger-summary-json` |
| Per-mutator allowlist / denylist in config | `enable_mutators`, `disable_mutators` |
| Extra flags for every `go test` call | `--test-flags` |
| Vet disabled for built-in `go test` runs (`-vet=off`) | `--test-flags=-vet=all` to re-enable |
| Mutant runs stop at the first failing test (`-failfast`) | `--test-flags=-failfast=false` to run every test |
| Fine-grained output filter | `--output-statuses` |
| Quiet mode — suppress killed/skip noise | `--quiet` |
| Suppress diff output | `--no-diffs` |
| Dry-run mode — count mutations without running tests | `--dry-run` |
| Generate-only mode — write mutant sources without running tests, reports, baseline update, or gates | `--no-exec` |
| Baseline pre-flight check — fail fast if tests already broken | default (was `--noop`) |
| Fail on any escape without a score threshold | `--fail-on-escaped` |
| Run a single mutant by stable ID | `--run-mutant-id` |
| Scale per-mutation timeout by baseline run time | `--timeout-coefficient` |
| Live progress display | automatic on TTY |

```bash
go install github.com/quality-gates/mutago/v2/cmd/mutago@latest
```

Full documentation: https://quality-gates.github.io/mutago/

Forked from [avito-tech/mutago](https://github.com/avito-tech/mutago), itself a fork of [zimmski/go-mutesting](https://github.com/zimmski/go-mutesting).

## <a name="table-of-content"></a>Table of contents

- [What is mutation testing?](#what-is-mutation-testing)
- [How do I use mutago?](#how-do-i-use-mutago)
  - [Blacklist false positives](#black-list-false-positives)
  - [Quality gates](#quality-gates)
  - [Git diff filtering](#git-diff)
  - [Baseline — only fail on new escapes](#baseline)
  - [LLM-ready report](#agentic-json)
  - [Live progress](#progress)
  - [CI integration (GitHub Actions)](#ci-integration)
  - [JSON output schemas](#json-outputs)
  - [Mutation control via annotations](#mutation-annotations)
- [How do I write my own mutation exec commands?](#write-mutation-exec-commands)
- [Which mutators are implemented?](#list-of-mutators)
- [Other mutation testing tools for Go](#other-projects)
- [Can I make feature requests and report bugs and problems?](#feature-request)

## <a name="what-is-mutation-testing"></a>What is mutation testing?

The definition of mutation testing is best quoted from Wikipedia:

> Mutation testing (or Mutation analysis or Program mutation) is used to design new software tests and evaluate the quality of existing software tests. Mutation testing involves modifying a program in small ways. Each mutated version is called a mutant and tests detect and reject mutants by causing the behavior of the original version to differ from the mutant. This is called killing the mutant. Test suites are measured by the percentage of mutants that they kill. New tests can be designed to kill additional mutants.
> <br/>-- <cite>[https://en.wikipedia.org/wiki/Mutation_testing](https://en.wikipedia.org/wiki/Mutation_testing)</cite>

> Tests can be created to verify the correctness of the implementation of a given software system, but the creation of tests still poses the question whether the tests are correct and sufficiently cover the requirements that have originated the implementation.
> <br/>-- <cite>[https://en.wikipedia.org/wiki/Mutation_testing](https://en.wikipedia.org/wiki/Mutation_testing)</cite>

Although the definition focuses on finding code paths not covered by tests, other flaws can be found too. Mutation testing can for example uncover dead and unneeded code.

Mutation testing is also especially interesting for comparing automatically generated test suites with manually written ones.

It is also one of the strongest tools available for keeping AI-generated code honest. AI tools write plausible-looking code that often slips past code review. Mutation testing checks whether your tests would actually catch a bug — not just whether the code looks right.

## <a name="how-do-i-use-mutago"></a>How do I use mutago?

Install the binary with `go install`:

```bash
go install -v github.com/quality-gates/mutago/v2/...
```

The binary's help can be invoked by executing the binary without arguments or with the `--help` argument.

```bash
mutago --help
```

> **Note**: This README describes only a few of the available arguments. It is therefore advisable to examine the output of the `--help` argument.

The targets of the mutation testing can be defined as arguments to the binary. Every target can be either a Go source file, a directory or a package. Directories and packages can also include the `...` wildcard pattern which will search recursively for Go source files. Test source files with the suffix `_test` are excluded, since this would interfere with the testing process most of the time.

As with `go list`, a recursive directory pattern such as `./...` stops at any subdirectory that has its own `go.mod`, even if `go.work` lists that module. To mutate a workspace module as well, name it: `mutago ./... ./tools/...`. In a repository with a `go.work` file but no root `go.mod`, name each module, because `./...` matches nothing.

The following example gathers all Go files from the given targets and generates mutations with all available mutators.

```bash
mutago parse.go example/ github.com/quality-gates/mutago/v2/mutator/...
```

Every mutation has to be tested using an [exec command](#write-mutation-exec-commands). By default the built-in exec command is used, which tests a mutation using the following steps:

- Use a Go overlay to compile the mutation in place of the original file.
- Execute all tests of the package of the mutated file, with `go vet` disabled (`-vet=off`) so a vet diagnostic on mutated code is not miscounted as a kill. Pass your own `-vet` via `--test-flags` to re-enable it. The run uses `-failfast`, so no new tests start after the first failure.
- Report if the mutation was killed.

Alternatively the `--exec` argument can be used to invoke an external exec command. Empty or whitespace-only commands select the built-in runner. Custom commands run with one worker and keep `--exec-timeout` as their timeout. With `--exec`, `--per-test` and a positive `--timeout-coefficient` are ignored with warnings on stderr, even without `--verbose`. `--test-flags` still applies to Go coverage preparation under `--exec --coverage`, but is never appended to script arguments; without coverage, unused test flags produce a warning. The [/scripts/exec](/scripts/exec) directory holds basic exec commands for Go projects. The [test-mutated-package.sh](/scripts/exec/test-mutated-package.sh) script implements all steps and almost all features of the built-in exec command. It can be for example used to test the [github.com/quality-gates/mutago/v2/example](/example) package.

The bundled scripts use a Go overlay and leave the source file and any existing `.tmp` backup unchanged, even if the script times out or is cancelled. Tests that read the source file from disk see the original, while compiled Go code sees the mutation. Keep `overlay.sh` beside either script when copying it. Other custom commands are responsible for their own file changes. Mutago forwards `--no-diffs` to every custom command as `MUTATE_NO_DIFFS`; the bundled scripts suppress the diffs they print when it is `true`, but arbitrary custom commands may ignore it, so `--no-diffs` does not filter their output.

```bash
mutago --exec "$GOPATH/src/github.com/quality-gates/mutago/scripts/exec/test-mutated-package.sh" github.com/quality-gates/mutago/v2/example
```

The execution will print the following output.

```diff
KILLED example/example.go:18 (statement/remove)
KILLED example/example.go:22 (branch/if)
KILLED example/example.go:24 (numbers/incrementer)
--- Original
+++ New
@@ -16,7 +16,7 @@
        }

        if n < 0 {
-               n = 0
+
        }

        n++
ESCAPED example/example.go:17 (statement/remove)
KILLED example/example.go:26 (arithmetic/base)
KILLED example/example.go:28 (expression/remove)
--- Original
+++ New
@@ -24,7 +24,6 @@
        n += bar()

        bar()
-       bar()

        return n
 }
ESCAPED example/example.go:25 (statement/remove)
KILLED example/example.go:30 (branch/if)
The mutation score is 75.00% (6 killed, 2 escaped, 0 errored, 0 not covered, 0 skipped, 8 total)
The covered-code mutation score is 0.00%
```

The output shows eight mutations. Six were killed (tests detected the mutation — shown as `KILLED`). Two escaped (tests didn't catch them — shown as `ESCAPED`), and their diffs are printed so you can write a test to cover the gap.

The summary shows the **mutation score** (MSI): killed / total. For the example above, 6/8 = 75.00%. A score of 100% means every mutation was caught.

Skipped and errored mutants count toward the total but not as kills. A test binary killed by a signal without a reported test failure counts as an error. Covered-code MSI uses the same calculation after excluding not-covered mutants.

### <a name="black-list-false-positives"></a>Blacklist false positives

Mutation testing can produce false positives when the mutated code path is never reachable, or when the unoptimized path produces the same result as the optimized one. These cases are not bugs in your tests — they just aren't worth tracking down.

Use `--blacklist` with a file that lists the MD5 checksum of each mutation to ignore (one per line). Checksums are derived from the mutated file, the position of the change, and only the lines that actually changed, so they stay valid when unrelated code in the same file is edited. Checksums generated by mutago v2.10.1 or earlier are not valid for v2.10.2 and later.

To get the checksum for a mutation, run mutago with `--debug` and copy the 32-character hex string printed next to the mutation. For example, a result line looks like this:

```
ESCAPED example/example.go:25 (statement/remove) [checksum: a1b2c3d4e5f60123456789abcdef0123]
```

Copy only the value after `checksum:` into a blacklist file:

```
a1b2c3d4e5f60123456789abcdef0123
```

The blacklist file, which is named `example.blacklist` in this example, can then be used to invoke mutago.

```bash
mutago --blacklist example.blacklist github.com/quality-gates/mutago/v2/example
```

The execution will print the following output.

```diff
KILLED example/example.go:18 (statement/remove)
KILLED example/example.go:22 (branch/if)
KILLED example/example.go:24 (numbers/incrementer)
--- Original
+++ New
@@ -16,7 +16,7 @@
        }

        if n < 0 {
-               n = 0
+
        }

        n++
ESCAPED example/example.go:17 (statement/remove)
KILLED example/example.go:26 (arithmetic/base)
KILLED example/example.go:28 (expression/remove)
KILLED example/example.go:30 (branch/if)
The mutation score is 85.71% (6 killed, 1 escaped, 0 errored, 0 not covered, 0 skipped, 7 total)
The covered-code mutation score is 0.00%
```

By comparing this output to the original output we can state that we now have 7 mutations instead of 8.

### <a name="skip-make-args"></a>Skipping make() arguments mutation

Before this filter, numeric arguments in make() calls for slices, maps, and channels were mutated by incrementer/decrementer mutators, leading to false positives or invalid code:

```go
// Original code
slice := make([]int, 0)   // Capacity argument (0) was mutated
channel := make(chan int, 0) // Buffer argument (0) was mutated

// Mutated versions
slice := make([]int, 1)    // Incrementer mutation
slice := make([]int, -1)   // Decrementer mutation
```

These mutations are almost always irrelevant because:

1. They don't affect logical correctness
2. Capacity/length arguments are typically intentional
3. Tests rarely validate exact allocation sizes

The filter prevents mutations in make() arguments for slices, maps, and channels.

### <a name="quality-gates"></a>Quality gates

Use `--min-msi` and `--min-covered-msi` to fail CI if mutation scores drop below a threshold. The tool exits with code 4 when a gate isn't met.

If any mutant cannot be tested because execution errors, mutago exits with code 3 even when a score gate passes. It still writes requested reports, but `--update-baseline` leaves the baseline unchanged.

```bash
mutago --min-msi 60 --min-covered-msi 80 ./...
```

Add `--coverage` to generate a coverage profile first. Mutants on uncovered lines skip test execution, are marked "not covered", and are excluded from the covered-MSI denominator (so you're not penalised for code your tests don't reach at all).

```bash
mutago --coverage --min-msi 50 --min-covered-msi 75 ./...
```

Because Go coverage profiles do not record separate coverage counters for `switch` or `select` case condition expressions, mutations in a clause head (its `case` or `default` keyword, condition, and colon) are treated as covered whenever their enclosing statement header is covered. Clause bodies continue to use their own line coverage. Note that a covered switch header indicates the switch ran, but cannot prove an earlier clause did not shadow later ones (shadowed conditions will test and report as escaped mutants rather than being silently marked not-covered).

The final summary includes a per-mutator breakdown so you can see which mutation types your tests are weakest against.

By default mutago runs the test suite once without any mutations first (the baseline pre-flight check). If the clean suite already fails — the package does not compile, or a test is red — mutago exits immediately with a tool error (exit 3) rather than producing meaningless results. The `--noop` flag is kept for backward compatibility but has no effect; the check is always on for normal runs (it is skipped under `--coverage`, `--no-exec`, `--dry-run`, or a custom `--exec`).

Before generating any mutants, mutago checks target packages for load and type errors. If any are found, it reports the error count and package diagnostics and stops with a tool error (exit 3), even when `go test` builds successfully. This prevents incomplete type information from silently dropping mutants, and also applies to `--dry-run` and `--no-exec`.

If a generated mutant does not compile, it is skipped rather than counted as killed by a test.

You can run mutago from outside the targets' module, such as from a parent directory or from another module. It runs `go` in the targets' module, so the result matches a run from inside it. Targets that span more than one module, or are not in a module, are a tool error (exit 3); run mutago once per module. This check is skipped when a `go.work` workspace is in use, and when a custom `--exec` runs the tests.

Use `--timeout-coefficient` to scale the per-mutation timeout relative to an uncached baseline test-suite run (e.g. `--timeout-coefficient 3` allows each mutation up to 3× the clean run). The clean pre-flight run uses a generous cap so a suite slower than `--exec-timeout` can still be measured; the derived timeout then applies to mutant runs. Mutago adds `-count=1` unless `--test-flags` already contains a positive `-count=N`. More reliable than a fixed `--exec-timeout` on machines with variable load.

When `--coverage` is enabled, a failed clean coverage run stops Mutago with exit code 3. A partial coverage profile from failed tests is never used to classify mutants.

### <a name="git-diff"></a>Git diff filtering (CI mode)

`--git-diff-lines` limits mutation to lines changed since a given git ref. If you omit `--git-diff-base`, mutago uses the remote-tracking ref named by `origin/HEAD` (for example, `origin/main`), falling back to `master` if that symbolic ref cannot be resolved. The comparison is made against the **merge-base** of that ref and your current branch, so it mutates exactly the lines a pull request shows — even when your branch is behind the target. Commits that landed on the target branch after you branched off are not attributed to your work. Combine it with `--ignore-msi-with-no-mutations` so the gate passes cleanly on PRs that touch no mutable code.

```bash
mutago \
  --git-diff-lines \
  --git-diff-base master \
  --ignore-msi-with-no-mutations \
  --min-msi 80 \
  ./...
```

Add `--logger-github` to emit escaped mutants as GitHub Actions `::warning` annotations, so they show up inline on the PR diff.

### <a name="baseline"></a>Baseline — only fail on new escapes

If you have existing mutants that survive and your team has accepted them, you can record them in a baseline file. Future runs only fail when a *new* mutant escapes — not an already-known one.

Escaped-mutant failures direct you to add tests that fail on the mutants. Updating the baseline is a deliberate team decision to accept survivors.

```bash
# First run: record the current survivors and exit 0
mutago --update-baseline ./...

# Normal CI run: fail only if something new escapes
mutago --fail-on-escaped --baseline mutago-baseline.json ./...
```

Commit `mutago-baseline.json` to your repo. The baseline uses stable mutant IDs — they survive refactors that shift line numbers without changing the actual code. When one mutator makes the same change to identical lines in one file, each mutant gets its own ID, numbered in source order, so accepting one does not accept the others.

### <a name="agentic-json"></a>LLM-ready report

`--logger-agentic-json` writes `mutago-agentic.json`. Each escaped mutant gets a stable ID, the diff, surrounding context lines, nearby test file paths, a plain-English description of what the mutator did, and a hint for writing a killing test. Feed it to an LLM to get targeted test suggestions.

```bash
mutago --logger-agentic-json --quiet ./...
```

Use `--run-mutant-id` to re-run a single mutant by its stable ID (copy the `id` field from `mutago-agentic.json`). Other mutants are not classified or counted, and `--dry-run` counts only that mutant. Useful for iterating on a specific test gap without waiting for the full suite. A missing ID is reported as a tool error and exits with code 3; valid-ID runs suppress the summary and quality gates.

### <a name="progress"></a>Live progress

When running in a terminal, mutago shows a live progress line on stderr (killed / escaped / skip counts). It clears automatically before the final summary. It is suppressed in `--verbose`, `--debug`, and silent mode.

### <a name="ci-integration"></a>CI integration (GitHub Actions)

A minimal workflow that gates on mutation score. Adjust thresholds to match your project's baseline.

```yaml
name: Mutation Testing
on:
  push:
    branches: [master]
  pull_request:

jobs:
  mutating:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v6
      - uses: actions/setup-go@v6
        with:
          go-version: stable
      - run: go build -o /tmp/mutago ./cmd/mutago
      - run: |
          /tmp/mutago \
            --coverage \
            --min-msi 70 \
            --min-covered-msi 80 \
            --logger-github \
            ./...
```

`--logger-github` emits escaped mutants as `::warning` annotations that appear inline on the PR diff. `--coverage` excludes untested code from the covered-MSI denominator so you aren't penalised for dead code your tests never reach.

For GitLab, replace `--logger-github` with `--logger-gitlab`. This writes `mutago-gitlab.json` in GitLab Code Quality format, which GitLab CI picks up as a code quality report on merge requests. Both loggers write paths relative to the repository root, so they also work when `go.mod` lives in a subdirectory.

**Adopting gates on a legacy codebase**: record the current survivors first, then only fail on new regressions.

```bash
# Run once to capture current state
mutago --update-baseline ./...
git add mutago-baseline.json
git commit -m "chore: establish mutation baseline"

# CI: only fail if something new escapes
mutago --baseline mutago-baseline.json --fail-on-escaped ./...
```

### <a name="json-outputs"></a>JSON output schemas

With `json_output: true`, the full `report.json` stores original source text in
the top-level `sources` map, keyed by file path. Mutants reference that text via
`mutator.originalFilePath`; new reports omit the legacy per-mutant
`originalSourceCode` and `mutatedSourceCode` copies.

Each mutator includes `location.physical` and `location.coverage`, each with
`filename` and one-based `line`. Git scope, snippets, console links, and CI
annotations use physical coordinates; coverage follows `//line` directives.
The legacy `originalFilePath` (physical path) and `originalStartLine`
(directive-adjusted line) stay unchanged, so console and annotation lines can
differ from `originalStartLine`. IDs are unchanged. See
[JSON Output Schemas](docs/json-outputs.md) for details.

#### `--logger-summary-json`

Writes `mutago-summary.json` after each run. Useful for badges, dashboards, and downstream scripts.

```json
{
  "totalMutantsCount": 42,
  "killedCount": 35,
  "escapedCount": 5,
  "errorCount": 0,
  "skippedCount": 2,
  "notCoveredCount": 0,
  "msi": 0.8333,
  "coveredCodeMsi": 0.8333
}
```

| Field | Type | Description |
| :---- | :--- | :---------- |
| `totalMutantsCount` | int | Total mutations generated |
| `killedCount` | int | Mutations caught by tests |
| `escapedCount` | int | Mutations not caught (test gaps) |
| `errorCount` | int | Mutations that could not be classified because execution failed |
| `skippedCount` | int | Mutations skipped, including uncompilable mutants |
| `notCoveredCount` | int | Mutations on lines with no coverage (requires `--coverage`) |
| `msi` | float | Mutation Score Indicator: killed / total, range 0–1 |
| `coveredCodeMsi` | float | MSI restricted to covered lines, range 0–1 |

#### `--logger-agentic-json`

Writes `mutago-agentic.json` — a richer payload designed for LLM consumption. Each survived mutant gets a stable ID, the unified diff, surrounding context, nearby test file paths, a plain-English description, and a hint for writing a killing test.

```json
{
  "generated_at": "2026-05-19T08:13:38Z",
  "msi": 0.5857,
  "escaped_count": 5,
  "reminder": "A mutant is an example of how this code could be wrong...",
  "mutants": [
    {
      "id": "abc123",
      "file": "pkg/foo/foo.go",
      "line": 42,
      "mutator": "branch/if",
      "diff": "--- Original\n+++ Mutated\n...",
      "context_start_line": 39,
      "context_lines": ["func Foo() {", "  if x > 0 {", "  }"],
      "test_files": ["pkg/foo/foo_test.go"],
      "description": "Removes an if-block body so the condition becomes a no-op",
      "kill_hint": "Write a test that enters this branch and asserts the output or side effect it produces"
    }
  ]
}
```

| Field | Type | Description |
| :---- | :--- | :---------- |
| `generated_at` | string | RFC 3339 timestamp of the run |
| `msi` | float | Overall MSI as a 0–1 ratio |
| `escaped_count` | int | Number of survived mutants |
| `reminder` | string | Plain-English reminder about how to interpret mutants; included as context for LLMs |
| `mutants[].id` | string | Stable hash of file + mutator + diff — survives refactors and does not depend on how the file target is spelled |
| `mutants[].file` | string | Path to the mutated file, relative to the module root |
| `mutants[].line` | int | Line number of the mutation |
| `mutants[].mutator` | string | Mutator name (e.g. `branch/if`) |
| `mutants[].diff` | string | Unified diff of original vs mutated |
| `mutants[].context_start_line` | int | 1-based line number of `context_lines[0]`; anchors the snippet without guessing |
| `mutants[].context_lines` | []string | Surrounding source lines for orientation |
| `mutants[].test_files` | []string | Test files in the same package |
| `mutants[].description` | string | Human-readable description of what the mutator changed |
| `mutants[].kill_hint` | string | Concrete suggestion for a test that would kill this mutant |

Feed `mutago-agentic.json` to an LLM to get targeted test suggestions for each gap.

### <a name="mutation-annotations"></a>Mutation control via annotations

To further reduce false positives and provide granular control over mutations, 
mutago now supports special comment annotations. These allow you to exclude specific functions, lines, or patterns from mutation.

#### Annotation Types

1. `// mutator-disable-func` — disables all mutations in the function that follows it.

```go
// mutator-disable-func
func CalculateDiscount(price float64) float64 {
    return price * 0.9
}
```

2. `// mutator-disable-next-line <mutator1>, <mutator2>` — disables mutations on the next line. Omit the list, or use `*`, to disable every mutator.

```go
// mutator-disable-next-line
x = 42

// mutator-disable-next-line *
x = 42

// mutator-disable-next-line branch/if, numbers/incrementer
if x > 0 {
    y += 1
}

// mutator-disable-next-line numbers/*
y += 1
```

3. `// mutator-disable-regexp <pattern> <mutator1>, <mutator2>` — disables mutations on any line in the file matching the regex. Omit the mutator list, or use `*`, to disable every mutator. A pattern-only annotation is `// mutator-disable-regexp <pattern>`.

```go
s := MyStruct{name: "Go"}
s.Method()

// mutator-disable-regexp s\.Method\(\)
// mutator-disable-regexp s\.Method\(\) *
// mutator-disable-regexp s\.Method\(\) statement/*
```

Mutator names in annotations use the same patterns as `--disable`: an exact name, `*` for every mutator, or a trailing-`*` prefix such as `numbers/*`.

All mutation annotations only apply to the file where they are declared. There is no global/cross-file propagation.
Line-based annotations and `ignore_source_lines` match physical source lines; `//line` directives do not change their targets.

## <a name="write-mutation-exec-commands"></a>How do I write my own mutation exec commands?

A mutation exec command is invoked for each mutation. Commands should handle at least the following phases.

1. **Setup** the source to include the mutation.
2. **Test** the source by invoking the test suite and possibly other test functionality.
3. **Cleanup** all changes and remove all temporary assets.
4. **Report** if the mutation was killed.

It is important to note that each invocation should be isolated and therefore stateless. This means that an invocation must not interfere with other invocations.

A set of environment variables, which define exactly one mutation, is passed on to the command.

| Name            | Description                                                               |
| :-------------- | :------------------------------------------------------------------------ |
| MUTATE_CHANGED  | Defines the filename to the mutation of the original file.                |
| MUTATE_DEBUG    | Defines if debugging output should be printed.                            |
| MUTATE_ORIGINAL | Defines the filename to the original file which was mutated.              |
| MUTATE_PACKAGE  | Defines the import path of the original file.                             |
| MUTATE_TIMEOUT  | Defines a timeout which should be taken into account by the exec command. |
| MUTATE_VERBOSE  | Defines if verbose output should be printed.                              |
| MUTATE_NO_DIFFS | Defines if diff output should be suppressed (`--no-diffs`).               |
| TEST_RECURSIVE  | Defines if tests should be run recursively.                               |

A command must exit with an appropriate exit code.

| Exit code | Description                                                                                                   |
| :------   | :--------                                                                                                     |
| 0         | The mutation was killed. Which means that the test led to a failed test after the mutation was applied.       |
| 1         | The mutation is alive. Which means that this could be a flaw in the test suite or even in the implementation. |
| 2         | The mutation was skipped, since there are other problems e.g. compilation errors.                             |
| >2        | The mutation produced an unknown exit code which might be a flaw in the exec command.                         |

Note that `go test` exits with `1` both for a failing test and for a build failure, so the exit code alone cannot distinguish a killed mutant from one that never compiled. Check the output for `[build failed]` or `[setup failed]` and report exit code 2 in that case, as the shipped scripts do. Otherwise uncompilable mutants are counted as kills and inflate the mutation score.

Examples for exec commands can be found in the [scripts](/scripts/exec) directory.

## <a name="list-of-mutators"></a>Which mutators are implemented?

### Arithmetic mutators
#### arithmetic/base
| Name	         | Original | Mutated |
| :------------- | :------- | :------ |
| Plus           | +        | -       |
| Minus          | -        | +       |
| Multiplication | *        | /       |
| Division       | /        | *       |
| Modulus        | %        | *       |

#### arithmetic/bitwise
| Name	        | Original | Mutated |
| :------------ | :------- | :------ |
| BitwiseAnd    | &        | &#124;  |
| BitwiseOr     | &#124;   | &       |
| BitwiseXor    | ^        | &       |
| BitwiseAndNot | &^       | &       |
| ShiftRight    | \>>      | <<      |
| ShiftLeft     | <<       | \>>     |

#### arithmetic/assign_invert
Multiplication assignments (`*=`) whose right-hand side is constant zero are skipped to avoid division by zero compile errors.

| Name	           | Original | Mutated |
| :--------------- | :------- | :------ |
| AddAssign        | +=       | -=      |
| SubAssign        | -=       | +=      |
| MulAssign        | *=       | /=      |
| QuoAssign        | /=       | *=      |
| RemAssign        | %=       | *=      |
| AndAssign        | &=       | &#124;= |
| OrAssign         | &#124;=  | &=      |
| XorAssign        | ^=       | &=      |
| ShlAssign        | <<=      | \>>=    |
| ShrAssign        | \>>=     | <<=     |
| AndNotAssign     | &^=      | &=      |

#### arithmetic/assignment
Strips compound assignment operators, replacing them with plain `=`. Shift assignments (`<<=`, `>>=`) whose right-hand side is not assignable to the left-hand side, or whose untyped constant value overflows the left-hand side type, are skipped to avoid uncompilable mutants.

| Name	           | Original | Mutated |
| :--------------- | :------- | :------ |
| AddAssignment    | +=       | =       |
| SubAssignment    | -=       | =       |
| MulAssignment    | *=       | =       |
| QuoAssignment    | /=       | =       |
| RemAssignment    | %=       | =       |
| AndAssignment    | &=       | =       |
| OrAssignment     | &#124;=  | =       |
| XorAssignment    | ^=       | =       |
| SHLAssignment    | <<=      | =       |
| SHRAssignment    | \>>=     | =       |
| AndNotAssignment | &^=      | =       |

#### arithmetic/negate
Inverts unary minus expressions. Catches code that relies on a sign flip that tests don't verify. Signed integer minimum boundary constants (where positive inversion produces integer constant overflow) are skipped to avoid uncompilable mutants.

| Name          | Original | Mutated |
| :------------ | :------- | :------ |
| InvertNegation | -x      | +x      |

### Loop mutators
#### loop/break
Name	           | Original | Mutated  |
| :--------------- | :------- | :------- |
| Break            | break    | continue |
| Continue         | continue | break    |

#### loop/condition
Name	                 | Original | Mutated  |
| :--------------------- | :------- | :------- |
| for k < 100            | k < 100  | 1 < 1    |
| for i := 0; i < 5; i++ | i < 5    | 1 < 1    |

#### loop/range_break
It is a loop/condition-like mutator in its purpose: removing iterations from code.  
However, the implementation is slightly different. The mutator adds a break to the beginning of each range loop.

Name	             | Original Body | Mutated Body |
| :----------------- | :------------ | :----------- |
| for i,v := range x | without break | with break   |

### Numbers mutators
#### numbers/incrementer
Increments integer and float literals by 1. Maximum boundary literals for bounded integer types, any literal equal to `math.MaxInt64` (typed or untyped), and minimum signed-integer boundary constants under unary minus (e.g. `int8(-128)`), are skipped where incrementing would overflow.

Name	           | Original | Mutated  |
| :--------------- | :------- | :------- |
| IncrementInteger | 100      | 101      |
| IncrementFloat   | 10.1     | 11.1     |

#### numbers/decrementer
Decrements integer and float literals by 1. Zero literals in unsigned integer contexts and non-negative constant contexts (indexes, slice bounds, array lengths, and shift counts) are skipped where decrementing would produce uncompilable code.

Name	           | Original | Mutated  |
| :--------------- | :------- | :------- |
| DecrementInteger | 100      | 99       |
| DecrementFloat   | 10.1     | 9.1      |

#### numbers/float-negate
Replaces a float literal with its negation. Catches missing sign-handling in arithmetic.

| Name        | Original | Mutated |
| :---------- | :------- | :------ |
| FloatNegate | 3.14     | -3.14   |

### Composite mutators
#### composite/field-clear
Drops one keyed field from a composite literal (struct, map, or keyed array/slice literal), letting it fall back to its zero value. Targets fields that are set to a meaningful value but never asserted by a test — e.g. an options or config struct populated in full where only one or two fields actually matter to the suite. Fields already set to a zero value (`0`, `""`, `false`, `nil`), positional (unkeyed) elements, and fields whose removal would leave a local variable or import unused are skipped to avoid uncompilable mutants.

| Name       | Original                          | Mutated              |
| :--------- | :-------------------------------- | :------------------- |
| FieldClear | `Config{Timeout: 30, Retries: 3}` | `Config{Retries: 3}` |

### Concurrency mutators
#### concurrency/goroutine-remove
Removes the `go` keyword from goroutine launches, turning concurrent calls into synchronous ones. Kills tests that rely on goroutines running independently.

| Name            | Original       | Mutated   |
| :-------------- | :------------- | :-------- |
| GoroutineRemove | go f()         | f()       |

### Select mutators
#### select/case-remove
Empties the body of each `case` branch in a `select` statement, one at a time.

#### select/default-remove
Empties the `default` branch of a `select` statement.

### Conditional mutators
#### conditional/negated
Name	                          | Original | Mutated  |
| :------------------------------ | :------- | :------- |
| GreaterThanNegation          | \>       | <=       |
| LessThanNegation             | <        | \>=      |
| GreaterThanOrEqualToNegation | \>=      | <        |
| LessThanOrEqualToNegation    | <=       | \>       |
| Equal                           | ==       | !=       |
| NotEqual                        | !=       | ==       |

If you are looking for simple comparison mutators - see [expression-mutators](#expression-mutators)

#### conditional/bool-literal
Swaps `true`↔`false` in assignment right-hand sides and function call arguments. Finds hardcoded boolean values that tests never flip — e.g. a config flag that always stays at its default.

| Name        | Original      | Mutated       |
| :---------- | :------------ | :------------ |
| BoolLiteral | x = true      | x = false     |

#### conditional/not
Removes the `!` operator from negated conditions in `if`, `for`, and `&&`/`||` expressions. Finds negations that tests never exercise the non-negated path of.

| Name           | Original    | Mutated |
| :------------- | :---------- | :------ |
| ConditionalNot | if !x { ... } | if x { ... } |

### Branch mutators
#### branch/case
Empties case bodies. When emptying a case would remove the enclosing function's terminating statement, the mutant keeps a zero-value `return` so it still compiles. Imported struct return types use the package name local to the source file, including aliases.

#### branch/if
Empties branches of `if` and `else if` statements. When emptying the branch would remove the enclosing function's terminating statement, the mutant keeps a zero-value `return` so it still compiles. Imported struct return types use the package name local to the source file, including aliases.

#### branch/else
Empties branches of `else` statements. When emptying the branch would remove the enclosing function's terminating statement, the mutant keeps a zero-value `return` so it still compiles. Imported struct return types use the package name local to the source file, including aliases.

### Expression mutators
#### expression/comparison
Searches for comparison operators, such as `>` and `<=`, and replaces them with similar operators to catch off-by-one errors, e.g. `>` is replaced by `>=`.

Name	               | Original | Mutated  |
| :------------------- | :------- | :------- |
| GreaterThan          | \>       | \>=      |
| LessThan             | <        | <=       |
| GreaterThanOrEqualTo | \>=      | \>       |
| LessThanOrEqualTo    | <=       | <        |

#### expression/logical
Swaps `&&` and `||` operators.

Name	      | Original | Mutated
| :--------- | :------- | :------
| LogicalAnd | &&       | &#124;&#124;
| LogicalOr  | &#124;&#124; | &&

#### expression/remove
Searches for `&&` and <code>\|\|</code> operators and makes each term of the operator irrelevant by using `true` or `false` as replacements. Operands whose removal would leave a local variable or import unused are skipped to avoid uncompilable mutants.

#### expression/context-nil
Replaces `context.Context` arguments at call sites with `nil`. Finds code paths that silently ignore a nil context instead of propagating it.

| Name       | Original          | Mutated        |
| :--------- | :---------------- | :------------- |
| ContextNil | f(ctx, x)         | f(nil, x)      |

#### expression/error-guard
Replaces the condition of `if err != nil` and `if err == nil` guards with a boolean constant. Finds error-handling branches that tests never exercise. Error guards whose condition is the only use of the error variable or import are skipped to avoid uncompilable mutants.

| Name       | Original          | Mutated         |
| :--------- | :---------------- | :-------------- |
| ErrNotNil  | if err != nil     | if false        |
| ErrIsNil   | if err == nil     | if true         |

#### expression/errorf-wrap
Downgrades the error-wrapping verb in `Errorf`-style calls from `%w` to `%v`. The message is byte-for-byte identical, but the returned error no longer wraps its cause, so `errors.Is` and `errors.As` against the original error stop matching. Finds code that wraps errors out of habit where no test ever unwraps the result.

| Name       | Original                      | Mutated                       |
| :--------- | :---------------------------- | :---------------------------- |
| ErrorfWrap | `fmt.Errorf("load: %w", err)` | `fmt.Errorf("load: %v", err)` |

#### expression/recover-clear
Neutralises a `recover()` call by rewriting it to `func() any { return nil }()`. Because both expressions have type `any` and an immediately invoked function call is valid in statement, defer, and expression contexts, the rewrite compiles cleanly everywhere while ensuring the recovered value is always nil. The guarded recovery branch never runs and a panic propagates. Finds deferred recovery blocks that no test exercises.

| Name         | Original                      | Mutated                                          |
| :----------- | :---------------------------- | :----------------------------------------------- |
| RecoverClear | `if r := recover(); r != nil` | `if r := func() any { return nil }(); r != nil` |

#### expression/string-literal
Replaces non-empty string literals in `==` and `!=` comparisons with `""`. Finds code that compares against a specific string value that tests never assert on — e.g. `if err.Error() == "not found"` where an empty-string match would still pass.

| Name          | Original                    | Mutated                  |
| :------------ | :-------------------------- | :----------------------- |
| StringLiteral | `s == "expected"`           | `s == ""`                |

### Statement mutators
#### statement/remove
Removes assignment, increment, decrement and expression statements.

#### statement/remove-self-assign
Removes self-assignment statements (`a = a`). These are typically dead code; this mutator confirms the surrounding tests don't accidentally rely on them.

#### statement/return
Replaces each return value with the zero value for its type (`false` for bool, `0` for int, `""` for string, `nil` for pointers and interfaces). Uses `go/types` for type resolution and preserves the package name local to the source file, including aliases, for imported struct types. When zeroing a return value whose only use was a local variable, emits a preceding `_ = x` assignment to keep the variable used and ensure the mutant compiles. Skips mutations that would leave an imported package unused. Finds functions whose return values tests never validate.

#### statement/defer-remove
Removes the `defer` keyword, turning deferred calls into immediate calls. Tests whether the timing of cleanup matters — e.g. mutex unlocks and file closes that must happen after the function body, not during it.

| Name        | Original   | Mutated |
| :---------- | :--------- | :------ |
| DeferRemove | defer f()  | f()     |

## Config file

There is a configuration file where you can fine-tune mutation testing.  
The config must be written in YAML format.  
If `--config` is provided, mutago will use that file. Otherwise no config file is used.  
The config contains the following parameters:  


| Name                 | Default value | Description                                                                                                                                                        |
|:---------------------| :------------ |:-------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| skip_without_test    | true          | Skip files without _test.go tests.                                                                                                                                 |
| skip_with_build_tags | true          | Skip test files that contain build constraints.                                                                                                                    |
| json_output          | false         | Writes a report.json file with the mutation test report.                                                                                                           |
| html_output          | false         | Writes a mutago-report.html file with the mutation test report.                                                                                              |
| silent_mode          | false         | Do not print mutation stats.                                                                                                                                       |
| min_msi              | 0             | Minimum required MSI (0–100). 0 means no gate.                                                                                                                    |
| min_covered_msi      | 0             | Minimum required covered-code MSI (0–100). 0 means no gate.                                                                                                       |
| exclude_dirs         | []string(nil) | File path prefixes to skip. Any file whose path starts with one of these strings is excluded. `vendor/` skips all files under vendor; `internal/generated` skips any path starting with that string. |
| disable_mutators     | []string(nil) | Mutator names to disable via config. Merged with `--disable` CLI flags. Supports trailing-`*` wildcard (e.g. `arithmetic/*`). Names that match no mutator print a warning on stderr. |
| enable_mutators      | []string(nil) | Allowlist: if non-empty, only matching mutators run. `--disable` can still exclude entries. Supports trailing-`*` wildcard. Names that match no mutator print a warning on stderr. |
| ignore_source_lines  | []string(nil) | List of regexes. Any physical source line matching one of these patterns is skipped entirely. Useful for suppressing mutations on generated code or boilerplate. Invalid regexes are ignored with a warning on stderr. |

Example config file:

```yaml
skip_without_test: true
min_msi: 70
min_covered_msi: 80
exclude_dirs:
  - vendor/
  - internal/generated
disable_mutators:
  - numbers/incrementer
  - numbers/decrementer
ignore_source_lines:
  - "// Code generated"
  - "nolint"
```

## <a name="write-mutators"></a>How do I write my own mutators?

Each mutator must implement the `Mutator` interface of the [github.com/quality-gates/mutago/v2/mutator](https://pkg.go.dev/github.com/quality-gates/mutago/v2/mutator#Mutator) package. The methods of the interface are described in detail in the source code documentation.

Additionally each mutator has to be registered with the `Register` function of the [github.com/quality-gates/mutago/v2/mutator](https://pkg.go.dev/github.com/quality-gates/mutago/v2/mutator#Mutator) package to make it usable by the binary.

Examples for mutators can be found in the [github.com/quality-gates/mutago/v2/mutator](https://pkg.go.dev/github.com/quality-gates/mutago/v2/mutator) package and its sub-packages.

## <a name="other-projects"></a>Other mutation testing tools for Go

The main active alternative is [gremlins](https://github.com/singerdmx/gremlins). This project is forked from [avito-tech/mutago](https://github.com/avito-tech/mutago), which has been inactive since late 2025.

**gremlins** is well-maintained and simple to use. It has a clean CLI and a solid set of mutators. It does not have MSI quality gates, a baseline file, coverage-aware filtering, or a git-diff mode, so it works well for local exploration but is harder to wire into CI in a way that fails only on new regressions.

**avito-tech/mutago** is the dormant upstream this project was forked from. This fork adds everything in the [features table](#features) above.

If you want the smallest possible tool to run locally and see which mutants survive, gremlins is a reasonable choice. If you want to enforce mutation score thresholds in CI, track accepted escapes in a baseline, or pipe results to an LLM for test suggestions, this tool is the better fit.

## Development checks

### Run the tests in Docker

Start in the repository root with Docker BuildKit enabled and internet access.
The build runs the Python tests to cache the modules they use. The image
includes the source, the `mutago` binary, and the development tools.

```bash
docker build -f dev.Dockerfile -t mutago-dev .
docker run --rm --cpus=2 --memory=2g mutago-dev
docker run --rm --cpus=2 --memory=2g mutago-dev make lint
docker run --rm --cpus=2 --memory=2g mutago-dev ./scripts/ci/toolchain-compat.sh
```

The default command runs `go test ./...`. The last command runs mutation tests
on a small Go package. For the full mutation gate without Git history, run
`./scripts/check-change.sh --full` in the image.

### Work on a checkout

To test local edits without rebuilding the image, mount a standalone clone.
Git hooks and changed-line checks need the clone's `.git` directory and history.

```bash
docker run --rm -it --cpus=2 --memory=2g -v "$PWD:/workspace" mutago-dev bash
```

Inside the shell, run `make test` for the race detector or
`make test ./internal/parser` for one package. Run `make install` to refresh
the installed binary after edits. Without Docker, install Go, a C compiler,
Git, Bash, GNU diff and Make, then run `make install-tools` for the hook tools.

After building and testing, stage new Go files and run the local self-mutation gate:

```bash
GOMAXPROCS=1 ./scripts/check-change.sh
```

The script checks changed lines against `origin/main`. It owns the package list,
timeout, and MSI thresholds used by pre-push and PR CI. Main CI runs the same
script with `--full`. See [CLAUDE.md](CLAUDE.md) for cache cleanup and shipping.

## <a name="feature-request"></a>Can I make feature requests and report bugs and problems?

Sure, just submit an [issue via the project tracker](https://github.com/quality-gates/mutago/issues/new) and I'll see what I can do.
