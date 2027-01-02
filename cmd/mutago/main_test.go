package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quality-gates/mutago/v2/internal/baseline"
	"github.com/quality-gates/mutago/v2/internal/models"
	"github.com/quality-gates/mutago/v2/internal/parser"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersionFlag(t *testing.T) {
	for _, flag := range []string{"--version", "-v"} {
		t.Run(flag, func(t *testing.T) {
			out := testMain(t, ".", []string{flag}, returnOk, "mutago dev")
			assert.Equal(t, "mutago dev\n", out)
		})
	}
}

func TestMainRejectsTargetTypeErrors(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module broken\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "broken.go"), "package broken\nfunc Add(a, b int) int { return a + b + undeclaredVar }\n")
	writeFixtureFile(t, filepath.Join(root, "broken_test.go"), "package broken\n")

	out := testMain(t, root, []string{"--workers", "1", "--exec-timeout", "10", "."}, returnError, "Cannot load target packages")
	assert.Contains(t, out, "broken:")
	assert.Contains(t, out, "undefined: undeclaredVar")
	assert.NotContains(t, out, "KILLED")
	assert.NotContains(t, out, "ESCAPED")
	assert.NotContains(t, out, "mutation score")
}

func TestMainErroredMutantsFailRunsAndLeaveBaselineIntact(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/errors\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "json_output: true\nenable_mutators:\n  - arithmetic/base\n")
	writeFixtureFile(t, filepath.Join(root, "calc.go"), `package errors
func Add(a, b int) int { return a + b }
func Sub(a, b int) int { return a - b }
func Mul(a, b int) int { return a * b }
`)
	writeFixtureFile(t, filepath.Join(root, "calc_test.go"), "package errors\n")
	allErrors := filepath.Join(root, "errors.sh")
	require.NoError(t, os.WriteFile(allErrors, []byte("#!/bin/sh\nexit 3\n"), 0o755))

	reportPath := filepath.Join(root, "report.json")
	previousReportPath := models.ReportFileName
	models.ReportFileName = reportPath
	t.Cleanup(func() { models.ReportFileName = previousReportPath })
	common := []string{"--workers", "1", "--exec-timeout", "5", "--config", "mutago.yml"}

	out := testMain(t, root, append([]string{"--exec", allErrors, "--min-msi", "90"}, append(common, ".")...), returnError, "mutation score")
	assert.Contains(t, out, "The mutation score is 0.00%")
	data, err := os.ReadFile(reportPath)
	require.NoError(t, err)
	var report struct {
		Stats        models.Stats    `json:"stats"`
		Errored      []models.Mutant `json:"errored"`
		MutatorStats []struct {
			Killed  int64 `json:"killed"`
			Errored int64 `json:"errored"`
			Total   int64 `json:"total"`
		} `json:"mutatorStats"`
	}
	require.NoError(t, json.Unmarshal(data, &report))
	require.NotEmpty(t, report.Errored)
	require.NotEmpty(t, report.MutatorStats)
	assert.Equal(t, 0.0, report.Stats.Msi)
	for _, stats := range report.MutatorStats {
		assert.Zero(t, stats.Killed)
		assert.Equal(t, stats.Total, stats.Errored)
	}

	baselinePath := filepath.Join(root, "baseline.json")
	originalBaseline := "{\"version\":1,\"mutants\":[{\"id\":\"keep\"}]}\n"
	writeFixtureFile(t, baselinePath, originalBaseline)
	require.NoError(t, os.Remove(reportPath))
	testMain(t, root, append([]string{"--exec", allErrors, "--update-baseline", "--baseline", baselinePath}, append(common, ".")...), returnError, "mutation score")
	assert.FileExists(t, reportPath)
	baselineData, err := os.ReadFile(baselinePath)
	require.NoError(t, err)
	assert.Equal(t, originalBaseline, string(baselineData))

	assert.NotEmpty(t, report.Errored[0].ID)
	single := testMain(t, root, append([]string{"--exec", allErrors, "--run-mutant-id", report.Errored[0].ID}, append(common, ".")...), returnError, "UNKNOWN exit code")
	assert.NotContains(t, single, "mutation score")

	marker := filepath.Join(root, "first-run")
	mixed := filepath.Join(root, "mixed.sh")
	require.NoError(t, os.WriteFile(mixed, []byte(fmt.Sprintf("#!/bin/sh\nif [ -e %q ]; then exit 0; fi\ntouch %q\nexit 3\n", marker, marker)), 0o755))
	testMain(t, root, append([]string{"--exec", mixed, "--min-msi", "50"}, append(common, ".")...), returnError, "mutation score")
	data, err = os.ReadFile(reportPath)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &report))
	assert.Positive(t, report.Stats.KilledCount)
	assert.Equal(t, int64(1), report.Stats.ErrorCount)
	assert.GreaterOrEqual(t, report.Stats.Msi, 0.5)
}

func TestMainSimple(t *testing.T) {
	testMain(
		t,
		"../../example",
		[]string{"--debug", "--exec-timeout", "1"},
		returnOk,
		"mutation score",
	)
}

func TestMainDecrementerSkipsNonNegativeContexts(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/decrementer\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - numbers/decrementer\n")
	writeFixtureFile(t, filepath.Join(root, "example.go"), `package example

func GetFirst(xs []int) int { return xs[0] }

func CheckNonNegativeContexts(xs []int, n uint) {
	_ = xs[0]
	_ = xs[0:]
	_ = xs[:0]
	_ = xs[:0:0]
	var a [0]int
	_ = a
	_ = make(chan int, 0)
	_ = n << 0
	n <<= 0
}
`)
	writeFixtureFile(t, filepath.Join(root, "example_test.go"), `package example

import "testing"

func TestGetFirst(t *testing.T) {
	if GetFirst([]int{42}) != 42 {
		t.Fatal("wrong result")
	}
}
`)

	out := testMain(t, root, []string{"--verbose", "--workers", "1", "--exec-timeout", "30", "--config", "mutago.yml", "."}, returnOk, "mutation score")
	assert.NotContains(t, out, "SKIP example.go")
	assert.NotContains(t, out, "Mutation did not compile")
}

func TestMainUnknownRunMutantID(t *testing.T) {
	out := testMain(
		t,
		"../../example",
		[]string{"--workers", "1", "--exec-timeout", "1", "--run-mutant-id", "nosuchid"},
		returnError,
		`No mutant with ID "nosuchid" was found`,
	)
	assert.NotContains(t, out, "mutation score")
}

// TestMainRunMutantIDScopesOtherMutants covers #276: --run-mutant-id decides
// scope at discovery, so other mutants are not classified, printed, or counted,
// and --dry-run reports the same count a real run admits.
func TestMainRunMutantIDScopesOtherMutants(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/scopebug\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - arithmetic/base\n")
	writeFixtureFile(t, filepath.Join(root, "calc.go"), "package scopebug\n\nfunc Add(a, b int) int { return a + b }\n\nfunc Sum(a, b int) int { return a - b }\n")
	writeFixtureFile(t, filepath.Join(root, "calc_test.go"), "package scopebug\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tAdd(1, 2)\n}\n")

	agenticPath := filepath.Join(root, "mutago-agentic.json")
	summaryPath := filepath.Join(root, "mutago-summary.json")
	prevAgentic := models.ReportAgenticJSONFileName
	prevSummary := models.ReportSummaryJSONFileName
	models.ReportAgenticJSONFileName = agenticPath
	models.ReportSummaryJSONFileName = summaryPath
	t.Cleanup(func() {
		models.ReportAgenticJSONFileName = prevAgentic
		models.ReportSummaryJSONFileName = prevSummary
	})

	common := []string{"--workers", "1", "--exec-timeout", "30", "--config", "mutago.yml", "."}
	testMain(t, root, append([]string{"--logger-agentic-json"}, common...), returnOk, "mutation score")

	addID, sumID := scopeBugIDs(t, agenticPath)
	require.NotEqual(t, addID, sumID)

	covered := testMain(t, root, append([]string{"--coverage", "--run-mutant-id", addID, "--logger-summary-json"}, common...), returnOk, "ESCAPED")
	assert.NotContains(t, covered, "NOT COVERED")
	assert.NotContains(t, covered, "mutation score")
	assert.NotContains(t, covered, "calc.go:5")
	assertSummaryCounts(t, summaryPath, 1, 0)

	dry := testMain(t, root, append([]string{"--dry-run", "--run-mutant-id", addID}, common...), returnOk, "1 mutation(s) would be generated")
	assert.NotContains(t, dry, "2 mutation(s) would be generated")

	generate := func(selection ...string) []string {
		t.Helper()
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)
		args := append([]string{"--no-exec", "--do-not-remove-tmp-folder"}, selection...)
		out := testMain(t, root, append(args, common...), returnOk, "Cannot do a mutation testing summary")
		assert.NotContains(t, out, "No mutant with ID")
		files, err := filepath.Glob(filepath.Join(tmp, "mutago-*", "calc.go.[0-9]*"))
		require.NoError(t, err)
		var sources []string
		for _, file := range files {
			data, err := os.ReadFile(file)
			require.NoError(t, err)
			sources = append(sources, string(data))
		}
		return sources
	}
	all := generate()
	selected := generate("--run-mutant-id", addID)
	require.Len(t, selected, 1)
	assert.Contains(t, all, selected[0])
	assert.Greater(t, len(all), len(selected))
	assert.Contains(t, selected[0], "func Add(a, b int) int { return a - b }")
	assert.Contains(t, selected[0], "func Sum(a, b int) int { return a - b }")

	uncovered := testMain(t, root, append([]string{"--coverage", "--run-mutant-id", sumID, "--logger-summary-json"}, common...), returnOk, "NOT COVERED")
	assert.NotContains(t, uncovered, "No mutant with ID")
	assert.NotContains(t, uncovered, "KILLED")
	assert.NotContains(t, uncovered, "ESCAPED")
	assert.NotContains(t, uncovered, "calc.go:3")
	assert.NotContains(t, uncovered, "mutation score")
	assertSummaryCounts(t, summaryPath, 1, 1)
}

func scopeBugIDs(t *testing.T, agenticPath string) (addID, sumID string) {
	t.Helper()
	data, err := os.ReadFile(agenticPath)
	require.NoError(t, err)
	var report struct {
		Mutants []struct {
			ID   string `json:"id"`
			Line int64  `json:"line"`
		} `json:"mutants"`
	}
	require.NoError(t, json.Unmarshal(data, &report))
	for _, m := range report.Mutants {
		switch m.Line {
		case 3:
			addID = m.ID
		case 5:
			sumID = m.ID
		}
	}
	require.NotEmpty(t, addID)
	require.NotEmpty(t, sumID)
	return addID, sumID
}

func assertSummaryCounts(t *testing.T, path string, total, notCovered int64) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var summary struct {
		TotalMutantsCount int64 `json:"totalMutantsCount"`
		NotCoveredCount   int64 `json:"notCoveredCount"`
		KilledCount       int64 `json:"killedCount"`
		EscapedCount      int64 `json:"escapedCount"`
		ErrorCount        int64 `json:"errorCount"`
		SkippedCount      int64 `json:"skippedCount"`
	}
	require.NoError(t, json.Unmarshal(data, &summary))
	assert.Equal(t, total, summary.TotalMutantsCount)
	assert.Equal(t, notCovered, summary.NotCoveredCount)
	assert.Equal(t, total, summary.KilledCount+summary.EscapedCount+summary.ErrorCount+summary.SkippedCount+summary.NotCoveredCount)
}

func TestMainDryRunGitDiffCountMatchesRealRun(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/scopediff\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - arithmetic/base\n")
	writeFixtureFile(t, filepath.Join(root, "calc.go"), "package scopediff\n\nfunc Add(a, b int) int { return a + b }\n\nfunc Sum(a, b int) int { return a - b }\n")
	writeFixtureFile(t, filepath.Join(root, "calc_test.go"), "package scopediff\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) { Add(1, 2) }\n")
	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "mutago@example.com")
	runGit(t, root, "config", "user.name", "mutago test")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "base")
	writeFixtureFile(t, filepath.Join(root, "calc.go"), "package scopediff\n\nfunc Add(a, b int) int { return a + b } // v2\n\nfunc Sum(a, b int) int { return a - b }\n")

	summaryPath := filepath.Join(root, "mutago-summary.json")
	prevSummary := models.ReportSummaryJSONFileName
	models.ReportSummaryJSONFileName = summaryPath
	t.Cleanup(func() { models.ReportSummaryJSONFileName = prevSummary })

	common := []string{"--workers", "1", "--exec-timeout", "30", "--git-diff-lines", "--git-diff-base", "HEAD", "--config", "mutago.yml", "."}
	dry := testMain(t, root, append([]string{"--dry-run"}, common...), returnOk, "mutation(s) would be generated")
	real := testMain(t, root, append([]string{"--logger-summary-json"}, common...), returnOk, "mutation score")
	assert.NotContains(t, real, "calc.go:5")

	var n int
	_, err := fmt.Sscanf(dry[strings.Index(dry, "Total: "):], "Total: %d", &n)
	require.NoError(t, err)
	data, err := os.ReadFile(summaryPath)
	require.NoError(t, err)
	var summary struct {
		TotalMutantsCount int64 `json:"totalMutantsCount"`
	}
	require.NoError(t, json.Unmarshal(data, &summary))
	assert.Equal(t, int64(n), summary.TotalMutantsCount)
	assert.Equal(t, 1, n)
}

func TestMainRecursive(t *testing.T) {
	testMain(
		t,
		"../../example",
		[]string{"--debug", "--exec-timeout", "1", "./..."},
		returnOk,
		"mutation score",
	)
}

func writeNestedModuleFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "outer"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "nested", "inner"), 0o755))
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/root\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - arithmetic/base\n")
	writeFixtureFile(t, filepath.Join(root, "nested", "go.mod"), "module example.com/nested\n\ngo 1.26.6\n")
	for dir, pkg := range map[string]string{"outer": "outer", "nested/inner": "inner"} {
		writeFixtureFile(t, filepath.Join(root, dir, pkg+".go"), "package "+pkg+"\n\nfunc Add(a, b int) int { return a + b }\n")
		writeFixtureFile(t, filepath.Join(root, dir, pkg+"_test.go"), "package "+pkg+"\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(3, 4) != 7 {\n\t\tt.Fatal(\"bad sum\")\n\t}\n}\n")
	}
	return root
}

func TestMainRecursiveSkipsNestedModule(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := writeNestedModuleFixture(t)

	out := testMain(t, root, []string{"--dry-run", "--config", "mutago.yml", "./..."}, returnOk, "outer/outer.go")
	assert.NotContains(t, out, "inner.go")
}

func TestMainNestedWorkspaceModuleNeedsItsOwnPattern(t *testing.T) {
	t.Setenv("GOWORK", "")
	root := writeNestedModuleFixture(t)
	writeFixtureFile(t, filepath.Join(root, "go.work"), "go 1.26.6\n\nuse (\n\t.\n\t./nested\n)\n")
	common := []string{"--workers", "1", "--exec-timeout", "30", "--config", "mutago.yml"}

	out := testMain(t, root, append(common, "./..."), returnOk, "KILLED outer/outer.go")
	assert.NotContains(t, out, "inner.go")

	out = testMain(t, root, append(common, "./nested/..."), returnOk, "KILLED nested/inner/inner.go")
	assert.NotContains(t, out, "outer.go")

	out = testMain(t, root, append(common, "./...", "./nested/..."), returnOk, "KILLED nested/inner/inner.go")
	assert.Contains(t, out, "KILLED outer/outer.go")
}

func TestMainRejectsPatternRootedInUnlistedNestedModule(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := writeNestedModuleFixture(t)

	testMain(t, root, []string{"--dry-run", "--config", "mutago.yml", "./nested/..."}, returnError, "does not contain package")
}

func TestMainFromOtherDirectory(t *testing.T) {
	testMain(
		t,
		"../..",
		[]string{"--debug", "--exec-timeout", "1", "github.com/quality-gates/mutago/v2/example"},
		returnOk,
		"mutation score",
	)
}

func TestMainMatch(t *testing.T) {
	testMain(
		t,
		"../../example",
		[]string{"--debug", "--exec", "../scripts/exec/test-mutated-package.sh", "--exec-timeout", "10", "--match", "baz", "./..."},
		returnOk,
		"mutation score",
	)

	// Acceptance criteria: clean checkout leaves no generated *.tmp files
	assert.NoFileExists(t, "../../example/sub/sub.go.tmp", "sub.go.tmp must not be left behind")
	err := filepath.Walk("../../example", func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(path, ".tmp") {
			t.Errorf("found leftover temporary file: %s", path)
		}
		return nil
	})
	assert.NoError(t, err)
}

func TestMainCleansUpTemporarySourceFiles(t *testing.T) {
	t.Run("cleans up generated tmp and preserves pre-existing on success", func(t *testing.T) {
		fixtureDir := t.TempDir()
		writeFixtureFile(t, filepath.Join(fixtureDir, "go.mod"), "module example.com/cleanup\n\ngo 1.22\n")
		origSource := "package cleanup\n\nfunc Foo() int { return 1 }\n"
		writeFixtureFile(t, filepath.Join(fixtureDir, "foo.go"), origSource)
		writeFixtureFile(t, filepath.Join(fixtureDir, "foo_test.go"), "package cleanup\n\nimport \"testing\"\n\nfunc TestFoo(t *testing.T) { if Foo() != 1 { t.Fail() } }\n")

		preExisting := filepath.Join(fixtureDir, "user.tmp")
		writeFixtureFile(t, preExisting, "user data")

		generatedTmp := filepath.Join(fixtureDir, "foo.go.tmp")
		execScript := filepath.Join(fixtureDir, "exec.sh")
		scriptContent := fmt.Sprintf("#!/bin/sh\necho 'mutated copy' > %q\necho 'mutated' > %q\nexit 0\n", generatedTmp, filepath.Join(fixtureDir, "foo.go"))
		require.NoError(t, os.WriteFile(execScript, []byte(scriptContent), 0755))

		testMain(
			t,
			fixtureDir,
			[]string{"--exec", execScript, "--exec-timeout", "5", "."},
			returnOk,
			"mutation score",
		)

		assert.NoFileExists(t, generatedTmp, "test-generated *.tmp file must be cleaned up on success")
		assert.FileExists(t, preExisting, "pre-existing user-owned *.tmp file must not be removed")
		restored, err := os.ReadFile(filepath.Join(fixtureDir, "foo.go"))
		require.NoError(t, err)
		assert.Equal(t, origSource, string(restored), "mutated source file must be restored")
	})

	t.Run("cleans up generated tmp and preserves pre-existing on failure", func(t *testing.T) {
		fixtureDir := t.TempDir()
		writeFixtureFile(t, filepath.Join(fixtureDir, "go.mod"), "module example.com/cleanup\n\ngo 1.22\n")
		origSource := "package cleanup\n\nfunc Foo() int { return 1 }\n"
		writeFixtureFile(t, filepath.Join(fixtureDir, "foo.go"), origSource)
		writeFixtureFile(t, filepath.Join(fixtureDir, "foo_test.go"), "package cleanup\n\nimport \"testing\"\n\nfunc TestFoo(t *testing.T) { if Foo() != 1 { t.Fail() } }\n")

		preExisting := filepath.Join(fixtureDir, "user.tmp")
		writeFixtureFile(t, preExisting, "user data")

		generatedTmp := filepath.Join(fixtureDir, "foo.go.tmp")
		execScript := filepath.Join(fixtureDir, "exec_fail.sh")
		// Script creates generated tmp file and exits with error
		scriptContent := fmt.Sprintf("#!/bin/sh\necho 'mutated copy' > %q\necho 'mutated' > %q\nexit 3\n", generatedTmp, filepath.Join(fixtureDir, "foo.go"))
		require.NoError(t, os.WriteFile(execScript, []byte(scriptContent), 0755))

		testMain(
			t,
			fixtureDir,
			[]string{"--exec", execScript, "--exec-timeout", "5", "--min-msi", "101", "."},
			returnError,
			"mutation score",
		)

		assert.NoFileExists(t, generatedTmp, "test-generated *.tmp file must be cleaned up on failure")
		assert.FileExists(t, preExisting, "pre-existing user-owned *.tmp file must not be removed")
		restored, err := os.ReadFile(filepath.Join(fixtureDir, "foo.go"))
		require.NoError(t, err)
		assert.Equal(t, origSource, string(restored), "mutated source file must be restored")
	})
}

func TestMainUnknownConfigField(t *testing.T) {
	testMain(
		t,
		"../../example",
		[]string{"--exec-timeout", "1", "--config", "../testdata/configs/configUnknownField.yml.test"},
		returnError,
		"Could not parse config file",
	)
}

func selectorWarningFixture(t *testing.T, config string) string {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/selectors\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), config)
	writeFixtureFile(t, filepath.Join(root, "value.go"), `package selectors

func Value(x int) int {
	if x > 0 {
		return 5
	}
	return 0
}
`)
	writeFixtureFile(t, filepath.Join(root, "value_test.go"), `package selectors

import "testing"

func TestValue(t *testing.T) {
	if got := Value(1); got != 5 {
		t.Fatalf("Value(1) = %d, want 5", got)
	}
}
`)
	return root
}

func TestMainWarnsOnUnknownDisableFlag(t *testing.T) {
	root := selectorWarningFixture(t, "")
	out := testMain(t, root, []string{"--dry-run", "--disable", "bogus", "--disable", "numbers/*", "--disable", "branch/if", "--config", "mutago.yml"}, returnOk, `warning: mutator selector "bogus" matches no registered mutator`)
	assert.NotContains(t, out, `"numbers/*" matches no`)
	assert.NotContains(t, out, `"branch/if" matches no`)
}

func TestMainWarnsOnUnknownConfigMutatorSelectors(t *testing.T) {
	root := selectorWarningFixture(t, "enable_mutators:\n  - branch/iff\ndisable_mutators:\n  - nope/*\n")
	out := testMain(t, root, []string{"--dry-run", "--config", "mutago.yml"}, returnOk, `warning: mutator selector "branch/iff" matches no registered mutator`)
	assert.Contains(t, out, `warning: mutator selector "nope/*" matches no registered mutator`)
}

func TestMainReadmeDisableNextLineExampleSuppressesIncrementer(t *testing.T) {
	source := func(directive string) string {
		return `package selectors

func Bump(x, step int) int {
	y := x
` + directive + `
	if x > 0 {
		y += step
	}
	return y
}
`
	}
	for _, tc := range []struct {
		directive string
		want      string
	}{
		{"", "numbers/incrementer: 1"},
		{"\t// mutator-disable-next-line branch/if, numbers/incrementer", "Total: 0 mutation(s)"},
	} {
		root := t.TempDir()
		writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/selectors\n\ngo 1.26.6\n")
		writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - numbers/incrementer\n")
		writeFixtureFile(t, filepath.Join(root, "bump.go"), source(tc.directive))
		writeFixtureFile(t, filepath.Join(root, "bump_test.go"), "package selectors\n\nimport \"testing\"\n\nfunc TestBump(t *testing.T) { _ = Bump(1, 1) }\n")
		testMain(t, root, []string{"--dry-run", "--config", "mutago.yml"}, returnOk, tc.want)
	}
}

func TestMainWarnsOnInvalidIgnoreSourceLinesRegex(t *testing.T) {
	root := selectorWarningFixture(t, "ignore_source_lines:\n  - 'return (5'\n  - 'return 0'\n")
	out := testMain(t, root, []string{"--dry-run", "--config", "mutago.yml"}, returnOk, `warning: invalid ignore_source_lines regex "return (5"`)
	assert.NotContains(t, out, `regex "return 0"`)
	assert.Equal(t, 1, strings.Count(out, "invalid ignore_source_lines regex"))
	assert.Contains(t, out, "statement/return: 1", "valid pattern must still skip the return 0 line")
}

func TestMainSkipWithoutTest(t *testing.T) {
	testMain(
		t,
		"../../example",
		[]string{"--debug", "--exec-timeout", "1", "--config", "../testdata/configs/configSkipWithoutTest.yml.test"},
		returnOk,
		"mutation score",
	)
}

func TestMainDefaultSkipWithoutTestAndBuildTags(t *testing.T) {
	out := testMain(
		t,
		"../..",
		[]string{"--list-files", "internal/importing/filepathfixtures"},
		returnOk,
		"internal/importing/filepathfixtures/second.go",
	)
	assert.NotContains(t, out, "first.go")
	assert.NotContains(t, out, "third.go")
	assert.NotContains(t, out, "fifth.go")
}

func TestMainConfigUnsetRetainsSkipDefaults(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "mutago.yml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("min_msi: 0\n"), 0644))

	out := testMain(
		t,
		"../..",
		[]string{"--config", cfgFile, "--list-files", "internal/importing/filepathfixtures"},
		returnOk,
		"internal/importing/filepathfixtures/second.go",
	)
	assert.NotContains(t, out, "first.go")
	assert.NotContains(t, out, "third.go")
	assert.NotContains(t, out, "fifth.go")
}

func TestMainConfigExplicitFalseAllowsUntestedFiles(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "mutago.yml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("skip_without_test: false\n"), 0644))

	out := testMain(
		t,
		"../..",
		[]string{"--config", cfgFile, "--list-files", "internal/importing/filepathfixtures"},
		returnOk,
		"internal/importing/filepathfixtures/first.go",
	)
	assert.Contains(t, out, "internal/importing/filepathfixtures/first.go")
	assert.NotContains(t, out, "third.go")
	assert.NotContains(t, out, "fifth.go")
}

func TestMainConfigExplicitFalseAllowsBuildTaggedFiles(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "mutago.yml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("skip_with_build_tags: false\n"), 0644))

	out := testMain(
		t,
		"../..",
		[]string{"--config", cfgFile, "--list-files", "internal/importing/filepathfixtures"},
		returnOk,
		"internal/importing/filepathfixtures/third.go",
	)
	assert.Contains(t, out, "internal/importing/filepathfixtures/third.go")
	assert.Contains(t, out, "internal/importing/filepathfixtures/fifth.go")
	assert.NotContains(t, out, "first.go")
}

func TestMainMinMsiPass(t *testing.T) {
	testMain(
		t,
		"../../example",
		[]string{"--debug", "--exec-timeout", "1", "--min-msi", "1"},
		returnOk,
		"mutation score",
	)
}

func TestMainMinMsiFail(t *testing.T) {
	// 101 exceeds the maximum possible MSI (100%) so the gate always fires.
	testMain(
		t,
		"../../example",
		[]string{"--debug", "--exec-timeout", "1", "--min-msi", "101"},
		returnMsiThresholdNotMet,
		"MSI",
	)
}

func TestMainMinCoveredMsiNoProfile(t *testing.T) {
	// Without --coverage the gate cannot be evaluated and must fail with a
	// clear message rather than silently comparing against 0.
	testMain(
		t,
		"../../example",
		[]string{"--debug", "--exec-timeout", "1", "--min-covered-msi", "90"},
		returnMsiThresholdNotMet,
		"Covered MSI cannot be checked",
	)
}

func TestMainJSONReport(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "mutago-main-test-")
	assert.NoError(t, err)

	reportFileName := "reportTestMainJSONReport.json"
	jsonFile := tmpDir + "/" + reportFileName
	if _, err := os.Stat(jsonFile); err == nil {
		err = os.Remove(jsonFile)
		assert.NoError(t, err)
	}

	models.ReportFileName = jsonFile

	testMain(
		t,
		"../../example",
		[]string{"--debug", "--exec-timeout", "1", "--config", "../testdata/configs/configForJson.yml.test"},
		returnOk,
		"mutation score",
	)

	info, err := os.Stat(jsonFile)
	assert.NoError(t, err)
	assert.NotNil(t, info)

	defer func() {
		err = os.Remove(jsonFile)
		if err != nil {
			fmt.Println("Error while deleting temp file")
		}
	}()

	jsonData, err := os.ReadFile(jsonFile)
	assert.NoError(t, err)

	var mutationReport models.Report
	err = json.Unmarshal(jsonData, &mutationReport)
	assert.NoError(t, err)

	s := mutationReport.Stats
	// Totals must be internally consistent.
	assert.Equal(t, s.TotalMutantsCount, s.KilledCount+s.EscapedCount+s.ErrorCount+s.SkippedCount+s.NotCoveredCount)
	// Something must have been mutated and tested.
	assert.Greater(t, s.KilledCount+s.EscapedCount, int64(0))
	// MSI must be a valid ratio.
	assert.GreaterOrEqual(t, s.Msi, 0.0)
	assert.LessOrEqual(t, s.Msi, 1.0)
	// Collection lengths must match the stat fields.
	assert.Equal(t, int(s.EscapedCount), len(mutationReport.Escaped))
	assert.Equal(t, int(s.KilledCount), len(mutationReport.Killed))
	assert.Nil(t, mutationReport.Errored)

	for i := 0; i < len(mutationReport.Escaped); i++ {
		assert.Contains(t, mutationReport.Escaped[i].ProcessOutput, "ESCAPED")
	}
	for i := 0; i < len(mutationReport.Killed); i++ {
		assert.Contains(t, mutationReport.Killed[i].ProcessOutput, "KILLED")
	}
}

func TestMainJSONReportDisabledWithoutConfig(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/reportoutput\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "value.go"), `package reportoutput

func Value() int { return 42 }
`)
	writeFixtureFile(t, filepath.Join(root, "value_test.go"), `package reportoutput

import "testing"

func TestValue(t *testing.T) {
	if got := Value(); got != 42 {
		t.Fatalf("Value() = %d, want 42", got)
	}
}
`)

	reportPath := filepath.Join(root, "report.json")
	previousReportFileName := models.ReportFileName
	models.ReportFileName = reportPath
	t.Cleanup(func() { models.ReportFileName = previousReportFileName })

	testMain(t, root, []string{"--exec-timeout", "5"}, returnOk, "mutation score")
	_, err := os.Stat(reportPath)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestMainJSONReportDisabledByConfig(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/reportoutput\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "json_output: false\nenable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(root, "value.go"), `package reportoutput

func Value() int { return 42 }
`)
	writeFixtureFile(t, filepath.Join(root, "value_test.go"), `package reportoutput

import "testing"

func TestValue(t *testing.T) {
	if got := Value(); got != 42 {
		t.Fatalf("Value() = %d, want 42", got)
	}
}
`)

	reportPath := filepath.Join(root, "report.json")
	previousReportFileName := models.ReportFileName
	models.ReportFileName = reportPath
	t.Cleanup(func() { models.ReportFileName = previousReportFileName })

	testMain(t, root, []string{"--config", "mutago.yml", "--exec-timeout", "5"}, returnOk, "mutation score")
	_, err := os.Stat(reportPath)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestMainExposesMutationChecksums(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/checksum\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "json_output: true\nenable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(root, "value.go"), "package checksum\n\nfunc Value() int {\n\treturn 42\n}\n")
	writeFixtureFile(t, filepath.Join(root, "value_test.go"), "package checksum\n")

	reportPath := filepath.Join(root, "report.json")
	agenticReportPath := filepath.Join(root, "mutago-agentic.json")
	previousReportFileName := models.ReportFileName
	previousAgenticReportFileName := models.ReportAgenticJSONFileName
	models.ReportFileName = reportPath
	models.ReportAgenticJSONFileName = agenticReportPath
	t.Cleanup(func() {
		models.ReportFileName = previousReportFileName
		models.ReportAgenticJSONFileName = previousAgenticReportFileName
	})

	runArgs := []string{
		"--debug",
		"--no-diffs",
		"--workers",
		"1",
		"--exec-timeout",
		"5",
		"--logger-agentic-json",
		"--config",
		filepath.Join(root, "mutago.yml"),
		".",
	}
	out := testMain(t, root, runArgs, returnOk, "mutation score")

	var report struct {
		Stats struct {
			Msi float64 `json:"msi"`
		} `json:"stats"`
		Escaped []struct {
			Checksum string `json:"checksum"`
		} `json:"escaped"`
	}
	reportData, err := os.ReadFile(reportPath)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(reportData, &report))
	require.NotEmpty(t, report.Escaped)
	checksum := report.Escaped[0].Checksum
	assert.Regexp(t, `^[0-9a-f]{32}$`, checksum)
	assert.Contains(t, out, checksum)

	var agenticReport struct {
		Msi     float64 `json:"msi"`
		Mutants []struct {
			ID       string `json:"id"`
			Checksum string `json:"checksum"`
		} `json:"mutants"`
	}
	agenticData, err := os.ReadFile(agenticReportPath)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(agenticData, &agenticReport))
	assert.Equal(t, report.Stats.Msi, agenticReport.Msi)
	assert.GreaterOrEqual(t, agenticReport.Msi, 0.0)
	assert.LessOrEqual(t, agenticReport.Msi, 1.0)
	require.NotEmpty(t, agenticReport.Mutants)
	assert.Equal(t, checksum, agenticReport.Mutants[0].Checksum)
	runMutantID := agenticReport.Mutants[0].ID
	require.NotEmpty(t, runMutantID)

	singleRunArgs := append([]string{"--run-mutant-id", runMutantID}, runArgs...)
	singleOut := testMain(t, root, singleRunArgs, returnOk, "ESCAPED")
	assert.NotContains(t, singleOut, "mutation score")

	blacklistPath := filepath.Join(root, "example.blacklist")
	writeFixtureFile(t, blacklistPath, checksum+"\n")
	blacklistArgs := append([]string{"--blacklist", blacklistPath}, runArgs...)
	blacklistedOut := testMain(t, root, blacklistArgs, returnOk, "mutation score")
	assert.NotContains(t, blacklistedOut, "ESCAPED")
}

// TestMainNestedStatementDiffsPreserveIndentation covers #354: a replaced
// statement inside a nested block must keep its indentation in the diff,
// so the closing brace does not appear to move out of the block.
func TestMainNestedStatementDiffsPreserveIndentation(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/clamp\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "json_output: true\nenable_mutators:\n  - statement/return\n  - branch/if\n")
	writeFixtureFile(t, filepath.Join(root, "clamp.go"), "package clamp\n\nfunc Clamp(v, lo, hi int) int {\n\tif v < lo {\n\t\treturn lo\n\t}\n\tif v > hi {\n\t\treturn hi\n\t}\n\treturn v\n}\n")
	writeFixtureFile(t, filepath.Join(root, "clamp_test.go"), "package clamp\n\nimport \"testing\"\n\nfunc TestClampRaisesALowValue(t *testing.T) {\n\tif got := Clamp(-1, 0, 10); got != 0 {\n\t\tt.Errorf(\"Clamp(-1, 0, 10) = %d, want 0\", got)\n\t}\n}\n")

	agenticReportPath := filepath.Join(root, "mutago-agentic.json")
	previousAgenticReportFileName := models.ReportAgenticJSONFileName
	models.ReportAgenticJSONFileName = agenticReportPath
	t.Cleanup(func() { models.ReportAgenticJSONFileName = previousAgenticReportFileName })

	out := testMain(t, root, []string{"--workers", "1", "--exec-timeout", "30", "--logger-agentic-json", "--config", filepath.Join(root, "mutago.yml"), "."}, returnOk, "mutation score")
	assert.Contains(t, out, "ESCAPED")

	data, err := os.ReadFile(agenticReportPath)
	require.NoError(t, err)
	var agentic struct {
		Mutants []struct {
			Mutator string `json:"mutator"`
			Diff    string `json:"diff"`
		} `json:"mutants"`
	}
	require.NoError(t, json.Unmarshal(data, &agentic))
	diffs := make(map[string]string, len(agentic.Mutants))
	for _, m := range agentic.Mutants {
		diffs[m.Mutator] = m.Diff
	}
	require.Contains(t, diffs, "statement/return")
	require.Contains(t, diffs, "branch/if")
	assert.Contains(t, diffs["statement/return"], "-\t\treturn hi\n+\t\treturn 0\n")
	assert.Contains(t, diffs["branch/if"], "-\t\treturn hi\n+\t\t_ = hi\n")
	for name, diff := range diffs {
		assert.NotContains(t, diff, "\n+}\n", "closing brace must not appear as an added line in %s diff: %q", name, diff)
		assert.NotContains(t, diff, "\n+\treturn 0\n", name)
		assert.NotContains(t, diff, "\n+\t_ = hi\n", name)
	}
}

func TestMainReportsOriginalASTLines(t *testing.T) {
	tmpDir := t.TempDir()
	reportPath := tmpDir + "/line-position-report.json"
	previousReportFileName := models.ReportFileName
	models.ReportFileName = reportPath
	t.Cleanup(func() { models.ReportFileName = previousReportFileName })

	testMain(
		t,
		"../../testdata/lineposition",
		[]string{"--exec-timeout", "5", "--config", "../configs/configLinePosition.yml.test"},
		returnOk,
		"mutation score",
	)

	jsonData, err := os.ReadFile(reportPath)
	assert.NoError(t, err)
	var report models.Report
	assert.NoError(t, json.Unmarshal(jsonData, &report))

	sourceData, err := os.ReadFile("../../testdata/lineposition/lineposition.go")
	assert.NoError(t, err)
	sourceLines := strings.Split(string(sourceData), "\n")
	expectedLines := make(map[int64]bool)
	for i, line := range sourceLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "x = x" || trimmed == "y = y" {
			expectedLines[int64(i+1)] = true
		}
	}

	mutants := append([]models.Mutant{}, report.Escaped...)
	mutants = append(mutants, report.Killed...)
	mutants = append(mutants, report.Skipped...)
	mutants = append(mutants, report.Errored...)
	mutants = append(mutants, report.NotCovered...)
	actualLines := make(map[int64]bool)
	for _, mutant := range mutants {
		assert.Equal(t, "statement/remove-self-assign", mutant.Mutator.MutatorName)
		line := mutant.Mutator.OriginalStartLine
		actualLines[line] = true
		if assert.Greater(t, line, int64(0)) && assert.LessOrEqual(t, line, int64(len(sourceLines))) {
			trimmed := strings.TrimSpace(sourceLines[line-1])
			assert.Contains(t, []string{"x = x", "y = y"}, trimmed)
		}
	}
	assert.Equal(t, expectedLines, actualLines)
}

func TestMainGitDiffDefaultUsesOriginHead(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/originhead\n\ngo 1.26.3\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(root, "origin.go"), "package originhead\n")
	writeFixtureFile(t, filepath.Join(root, "origin_test.go"), "package originhead\n\nimport \"testing\"\n\nfunc TestOrigin(t *testing.T) {}\n")

	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "mutago@example.com")
	runGit(t, root, "config", "user.name", "mutago test")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "base")
	runGit(t, root, "branch", "-M", "main")
	runGit(t, root, "checkout", "-qb", "origin-advance")
	writeFixtureFile(t, filepath.Join(root, "origin.go"), "package originhead\n\nfunc OnOrigin() int { return 2 }\n")
	runGit(t, root, "add", "origin.go")
	runGit(t, root, "commit", "-q", "-m", "origin main change")
	runGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	runGit(t, root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	runGit(t, root, "checkout", "-qb", "feature")
	writeFixtureFile(t, filepath.Join(root, "feature.go"), "package originhead\n\nfunc Feature() int { return 3 }\n")
	writeFixtureFile(t, filepath.Join(root, "feature_test.go"), "package originhead\n\nimport \"testing\"\n\nfunc TestFeature(t *testing.T) {}\n")
	runGit(t, root, "add", "feature.go", "feature_test.go")
	runGit(t, root, "commit", "-q", "-m", "feature change")

	common := []string{"--dry-run", "--workers", "1", "--exec-timeout", "30", "--git-diff-lines", "--config", "mutago.yml", "."}
	defaultOut := testMain(t, root, common, returnOk, "mutation(s) would be generated")
	explicitOut := testMain(t, root, append([]string{"--git-diff-base", "origin/main"}, common...), returnOk, "mutation(s) would be generated")
	assert.Equal(t, explicitOut, defaultOut)
	assert.Contains(t, defaultOut, "feature.go:")
	assert.NotContains(t, defaultOut, "origin.go:")
}

func TestMainGitDiffDefaultWorksWithoutLocalBaseBranch(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/originhead\n\ngo 1.26.3\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(root, "origin.go"), "package originhead\n\nfunc Value() int { return 1 }\n")
	writeFixtureFile(t, filepath.Join(root, "origin_test.go"), "package originhead\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) {}\n")

	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "mutago@example.com")
	runGit(t, root, "config", "user.name", "mutago test")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "base")
	runGit(t, root, "branch", "-M", "main")
	runGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	runGit(t, root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	runGit(t, root, "checkout", "-qb", "feature")
	writeFixtureFile(t, filepath.Join(root, "origin.go"), "package originhead\n\nfunc Value() int { return 2 }\n")
	runGit(t, root, "add", "origin.go")
	runGit(t, root, "commit", "-q", "-m", "feature change")
	runGit(t, root, "branch", "-D", "main")

	out := testMain(t, root, []string{"--dry-run", "--workers", "1", "--exec-timeout", "30", "--git-diff-lines", "--config", "mutago.yml", "."}, returnOk, "mutation(s) would be generated")
	assert.Contains(t, out, "origin.go:")
}

func TestMainGitDiffDefaultFallsBackToMaster(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/gitdifffallback\n\ngo 1.26.3\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(root, "value.go"), "package gitdifffallback\n\nfunc Value() int { return 1 }\n")
	writeFixtureFile(t, filepath.Join(root, "value_test.go"), "package gitdifffallback\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) {}\n")

	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "mutago@example.com")
	runGit(t, root, "config", "user.name", "mutago test")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "base")
	runGit(t, root, "branch", "-M", "master")
	runGit(t, root, "checkout", "-qb", "feature")
	writeFixtureFile(t, filepath.Join(root, "value.go"), "package gitdifffallback\n\nfunc Value() int { return 2 }\n")
	runGit(t, root, "add", "value.go")
	runGit(t, root, "commit", "-q", "-m", "feature change")

	out := testMain(t, root, []string{"--dry-run", "--workers", "1", "--exec-timeout", "30", "--git-diff-lines", "--config", "mutago.yml", "."}, returnOk, "mutation(s) would be generated")
	assert.Contains(t, out, "value.go:")
}

func TestMainGitDiffUsesOriginalASTLines(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/lineposition\n\ngo 1.26.3\n")
	writeFixtureFile(t, filepath.Join(root, "lineposition_test.go"), `package lineposition

import "testing"

func TestFunctionsReturnInput(t *testing.T) {
	for _, fn := range []func(int) int{NearTop, BelowComment} {
		if got := fn(7); got != 7 {
			t.Fatalf("function returned %d, want 7", got)
		}
	}
}
`)
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "json_output: true\nenable_mutators:\n  - statement/remove-self-assign\n")

	baseSource := `package lineposition

func NearTop(x int) int {
	x = x + 0
	return x
}

func BelowComment(y int) int {
	// This comment must not become the reported mutation line.
	y = y + 0
	return y
}
`
	changedSource := strings.ReplaceAll(baseSource, " = x + 0", " = x")
	changedSource = strings.ReplaceAll(changedSource, " = y + 0", " = y")
	writeFixtureFile(t, filepath.Join(root, "lineposition.go"), baseSource)
	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "mutago@example.com")
	runGit(t, root, "config", "user.name", "mutago test")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "base")
	writeFixtureFile(t, filepath.Join(root, "lineposition.go"), changedSource)

	reportPath := filepath.Join(root, "report.json")
	previousReportFileName := models.ReportFileName
	models.ReportFileName = reportPath
	t.Cleanup(func() { models.ReportFileName = previousReportFileName })

	testMain(
		t,
		root,
		[]string{"--exec-timeout", "5", "--git-diff-lines", "--git-diff-base", "HEAD", "--config", "mutago.yml"},
		returnOk,
		"mutation score",
	)

	jsonData, err := os.ReadFile(reportPath)
	require.NoError(t, err)
	var report models.Report
	require.NoError(t, json.Unmarshal(jsonData, &report))
	actualLines := make(map[int64]bool)
	for _, mutant := range append(report.Escaped, report.Killed...) {
		actualLines[mutant.Mutator.OriginalStartLine] = true
	}
	assert.Equal(t, map[int64]bool{4: true, 10: true}, actualLines)
}

func TestMainDryRunWithGitDiffLines(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/lineposition\n\ngo 1.26.3\n")
	writeFixtureFile(t, filepath.Join(root, "lineposition_test.go"), `package lineposition

import "testing"

func TestFunctionsReturnInput(t *testing.T) {
	for _, fn := range []func(int) int{NearTop, BelowComment} {
		if got := fn(7); got != 7 {
			t.Fatalf("function returned %d, want 7", got)
		}
	}
}
`)
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - statement/remove-self-assign\n")

	baseSource := `package lineposition

func NearTop(x int) int {
	x = x // v1
	return x
}

func BelowComment(y int) int {
	y = y
	return y
}
`
	// Only change NearTop (line 4), leave BelowComment (line 9) untouched.
	changedSource := strings.ReplaceAll(baseSource, "x = x // v1", "x = x // v2")
	writeFixtureFile(t, filepath.Join(root, "lineposition.go"), baseSource)
	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "mutago@example.com")
	runGit(t, root, "config", "user.name", "mutago test")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "base")
	writeFixtureFile(t, filepath.Join(root, "lineposition.go"), changedSource)

	// Dry-run with --git-diff-lines should report only 1 mutation.
	outWithDiff := testMain(
		t,
		root,
		[]string{"--dry-run", "--git-diff-lines", "--git-diff-base", "HEAD", "--config", "mutago.yml"},
		returnOk,
		"1 mutation(s) would be generated",
	)
	assert.Contains(t, outWithDiff, "statement/remove-self-assign")
	assert.NotContains(t, outWithDiff, "2 mutation(s) would be generated")

	// Dry-run without --git-diff-lines should report all 2 mutations.
	outWithoutDiff := testMain(
		t,
		root,
		[]string{"--dry-run", "--config", "mutago.yml"},
		returnOk,
		"2 mutation(s) would be generated",
	)
	assert.Contains(t, outWithoutDiff, "2 mutation(s) would be generated")
}

func writeFixtureFile(t *testing.T, path, contents string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(contents), 0644))
}

func cleanGitEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			env = append(env, e)
		}
	}
	return env
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	cmdArgs := append([]string{"-C", root}, args...)
	cmd := exec.Command("git", cmdArgs...)
	cmd.Env = cleanGitEnv()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestMainTestFlagsPassthrough(t *testing.T) {
	// --test-flags is passed to each go test invocation.
	// Using -count=1 forces real test runs (no cache) and should not break anything.
	// The flag value must be passed with = to prevent go-flags from mis-parsing
	// values that start with a hyphen.
	testMain(
		t,
		"../../example",
		[]string{"--exec-timeout", "1", "--test-flags=-count=1"},
		returnOk,
		"mutation score",
	)
}

func TestMainCustomExecWarnsForUnsupportedOptions(t *testing.T) {
	root, _ := adaptiveTimeoutFixture(t, "example.com/customwarnings")
	script := filepath.Join(root, "ok.sh")
	log := filepath.Join(root, "script.log")
	writeFixtureFile(t, script, "#!/bin/sh\nprintf '%s:%s\\n' \"$MUTATE_TIMEOUT\" \"$*\" >> \""+log+"\"\n")
	require.NoError(t, os.Chmod(script, 0755))
	out := testMain(t, root, []string{"--workers=1", "--exec-timeout=10", "--per-test", "--timeout-coefficient=3", "--test-flags=-count=1", "--exec=" + script, "--config=mutago.yml", "add.go"}, returnOk, "mutation score")
	for _, flag := range []string{"--per-test", "--timeout-coefficient", "--test-flags"} {
		assert.Contains(t, out, "Warning: "+flag)
		assert.Equal(t, 1, strings.Count(out, "Warning: "+flag))
	}
	assert.NotContains(t, out, "Adaptive timeout:")
	assert.NotContains(t, out, "Building per-test")
	calls, err := os.ReadFile(log)
	require.NoError(t, err)
	for _, call := range strings.Split(strings.TrimSpace(string(calls)), "\n") {
		assert.Equal(t, "10:", call)
	}
}

func TestMainCustomCoveragePreservesTaggedTests(t *testing.T) {
	root, _ := adaptiveTimeoutFixture(t, "example.com/customtags")
	root, err := filepath.EvalSymlinks(root)
	require.NoError(t, err)
	tests, err := os.ReadFile(filepath.Join(root, "add_test.go"))
	require.NoError(t, err)
	writeFixtureFile(t, filepath.Join(root, "integ_test.go"), "//go:build integ\n\n"+string(tests))
	writeFixtureFile(t, filepath.Join(root, "add_test.go"), "package adaptive\nimport \"testing\"\nfunc TestPlain(t *testing.T) {}\n")
	log := filepath.Join(root, "script.log")
	script := filepath.Join(root, "ok.sh")
	writeFixtureFile(t, script, "#!/bin/sh\nprintf '%s:%s\\n' \"$MUTATE_TIMEOUT\" \"$*\" >> \""+log+"\"\n")
	require.NoError(t, os.Chmod(script, 0755))
	out := testMain(t, root, []string{"--workers=1", "--exec-timeout=20", "--coverage", "--test-flags=-tags=integ", "--exec=" + script, "--config=mutago.yml", "add.go"}, returnOk, "mutation score")
	assert.NotContains(t, out, "Warning: --test-flags")
	assert.Contains(t, out, "0 not covered")
	calls, err := os.ReadFile(log)
	require.NoError(t, err, "covered mutants must invoke the custom script")
	assert.Contains(t, string(calls), "20:\n", "script receives the timeout but no Go test arguments")
}

func TestMainCoverageUsesSingleBaselineForAdaptiveTimeout(t *testing.T) {
	root, goLog := adaptiveTimeoutFixture(t, "example.com/adaptive")

	testMain(
		t,
		root,
		[]string{"--coverage", "--timeout-coefficient", "1", "--config", "mutago.yml", "add.go"},
		returnOk,
		"mutation score",
	)

	cleanTestRuns := cleanGoTestRuns(t, goLog)
	require.Len(t, cleanTestRuns, 1, "coverage should also provide the adaptive timeout baseline")
	assert.Contains(t, cleanTestRuns[0], "-count=1", "adaptive timeout baseline must bypass the test cache")
}

func TestMainCoveragePassesTimeoutFlag(t *testing.T) {
	root, goLog := adaptiveTimeoutFixture(t, "example.com/coveragetimeoutflag")

	testMain(
		t,
		root,
		[]string{"--coverage", "--exec-timeout", "7", "--config", "mutago.yml", "add.go"},
		returnOk,
		"mutation score",
	)

	cleanTestRuns := cleanGoTestRuns(t, goLog)
	require.NotEmpty(t, cleanTestRuns, "expected baseline test run")
	assert.Contains(t, cleanTestRuns[0], "-timeout 7s", "coverage baseline must pass configured execution timeout")
}

func TestMainAdaptiveTimeoutBypassesTestCacheWithoutCoverage(t *testing.T) {
	root, goLog := adaptiveTimeoutFixture(t, "example.com/adaptivenocoverage")

	testMain(
		t,
		root,
		[]string{"--timeout-coefficient", "1", "--config", "mutago.yml", "add.go"},
		returnOk,
		"mutation score",
	)

	cleanTestRuns := cleanGoTestRuns(t, goLog)
	var adaptiveBaselineRuns []string
	for _, run := range cleanTestRuns {
		if strings.Contains(run, "-timeout 300s") {
			adaptiveBaselineRuns = append(adaptiveBaselineRuns, run)
		}
	}
	require.Len(t, adaptiveBaselineRuns, 1)
	assert.Contains(t, adaptiveBaselineRuns[0], "-count=1", "adaptive timeout baseline must bypass the test cache")
}

func TestMainTimeoutCoefficientRescuesSlowCleanSuite(t *testing.T) {
	root, goLog := adaptiveTimeoutFixture(t, "example.com/slowadaptive")
	writeFixtureFile(t, filepath.Join(root, "add_test.go"), `package adaptive

import (
	"testing"
	"time"
)

func TestAdd(t *testing.T) {
	time.Sleep(2 * time.Second)
	if got := Add(1, 2); got != 3 {
		t.Fatalf("Add(1, 2) = %d, want 3", got)
	}
}
`)

	out := testMain(
		t,
		root,
		[]string{"--verbose", "--timeout-coefficient", "3", "--exec-timeout", "1", "--config", "mutago.yml", "add.go"},
		returnOk,
		"mutation score",
	)
	assert.NotContains(t, out, "Baseline test failed")
	assert.Contains(t, out, "Adaptive timeout:")
	assert.NotContains(t, out, "timed out after 1s")

	goLogBytes, err := os.ReadFile(goLog)
	require.NoError(t, err)
	for _, line := range strings.Split(string(goLogBytes), "\n") {
		if strings.Contains(line, "-overlay=") {
			assert.NotContains(t, line, "-timeout 1s", "mutant runs must use the derived timeout, not --exec-timeout")
		}
	}
}

func TestMainTimeoutCoefficientStillFailsRedBaseline(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/redadaptive\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "add.go"), `package redadaptive

func Add(a, b int) int { return a + b }
`)
	writeFixtureFile(t, filepath.Join(root, "add_test.go"), `package redadaptive

import "testing"

func TestAdd(t *testing.T) {
	t.Fatal("failing on purpose")
}
`)
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - arithmetic/base\n")

	testMain(
		t,
		root,
		[]string{"--timeout-coefficient", "3", "--exec-timeout", "1", "--config", "mutago.yml", "add.go"},
		returnError,
		"Baseline test failed",
	)
}

func TestMainExecTimeoutStillKillsSlowBaselineWithoutCoefficient(t *testing.T) {
	root, _ := adaptiveTimeoutFixture(t, "example.com/slowfixedtimeout")
	writeFixtureFile(t, filepath.Join(root, "add_test.go"), `package adaptive

import (
	"testing"
	"time"
)

func TestAdd(t *testing.T) {
	time.Sleep(2 * time.Second)
	if got := Add(1, 2); got != 3 {
		t.Fatalf("Add(1, 2) = %d, want 3", got)
	}
}
`)

	testMain(
		t,
		root,
		[]string{"--exec-timeout", "1", "--config", "mutago.yml", "add.go"},
		returnError,
		"timed out after 1s",
	)
}

func TestMainCoverageTimeoutCoefficientRescuesSlowCleanSuite(t *testing.T) {
	root, goLog := adaptiveTimeoutFixture(t, "example.com/slowcoveradaptive")
	writeFixtureFile(t, filepath.Join(root, "add_test.go"), `package adaptive

import (
	"testing"
	"time"
)

func TestAdd(t *testing.T) {
	time.Sleep(2 * time.Second)
	if got := Add(1, 2); got != 3 {
		t.Fatalf("Add(1, 2) = %d, want 3", got)
	}
}
`)

	out := testMain(
		t,
		root,
		[]string{"--verbose", "--coverage", "--timeout-coefficient", "3", "--exec-timeout", "1", "--config", "mutago.yml", "add.go"},
		returnOk,
		"mutation score",
	)
	assert.NotContains(t, out, "coverage test failed")
	assert.Contains(t, out, "Adaptive timeout:")

	goLogBytes, err := os.ReadFile(goLog)
	require.NoError(t, err)
	for _, line := range strings.Split(string(goLogBytes), "\n") {
		if strings.Contains(line, "-overlay=") {
			assert.NotContains(t, line, "-timeout 1s", "mutant runs must use the derived timeout, not --exec-timeout")
		}
	}
}

func TestMainAdaptiveTimeoutPreservesPositiveTestCount(t *testing.T) {
	root, goLog := adaptiveTimeoutFixture(t, "example.com/adaptivecount")

	testMain(
		t,
		root,
		[]string{"--coverage", "--timeout-coefficient", "1", "--test-flags=-count=2", "--config", "mutago.yml", "add.go"},
		returnOk,
		"mutation score",
	)

	cleanTestRuns := cleanGoTestRuns(t, goLog)
	require.Len(t, cleanTestRuns, 1)
	assert.Contains(t, cleanTestRuns[0], "-count=2")
	assert.NotContains(t, cleanTestRuns[0], "-count=1")
}

func adaptiveTimeoutFixture(t *testing.T, modulePath string) (string, string) {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module "+modulePath+"\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "add.go"), `package adaptive

func Add(a, b int) int { return a + b }
`)
	writeFixtureFile(t, filepath.Join(root, "add_test.go"), `package adaptive

import "testing"

func TestAdd(t *testing.T) {
	if got := Add(1, 2); got != 3 {
		t.Fatalf("Add(1, 2) = %d, want 3", got)
	}
}
`)
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - arithmetic/base\n")

	realGo, err := exec.LookPath("go")
	require.NoError(t, err)
	goLog := filepath.Join(t.TempDir(), "go-test.log")
	goWrapper := filepath.Join(t.TempDir(), "go")
	writeFixtureFile(t, goWrapper, `#!/bin/sh
if [ "$1" = test ]; then
  printf '%s\n' "$*" >> "$MUTAGO_GO_TEST_LOG"
fi
exec "$MUTAGO_REAL_GO" "$@"
`)
	require.NoError(t, os.Chmod(goWrapper, 0755))
	t.Setenv("MUTAGO_GO_TEST_LOG", goLog)
	t.Setenv("MUTAGO_REAL_GO", realGo)
	t.Setenv("PATH", filepath.Dir(goWrapper)+string(os.PathListSeparator)+os.Getenv("PATH"))
	return root, goLog
}

func cleanGoTestRuns(t *testing.T, goLog string) []string {
	t.Helper()
	log, err := os.ReadFile(goLog)
	require.NoError(t, err)
	var cleanTestRuns []string
	for _, line := range strings.Split(string(log), "\n") {
		if strings.HasPrefix(line, "test ") && !strings.Contains(line, "-overlay=") {
			cleanTestRuns = append(cleanTestRuns, line)
		}
	}
	return cleanTestRuns
}

func TestMainAdaptiveTimeoutRejectsZeroTestCount(t *testing.T) {
	testMain(
		t,
		"../../example",
		[]string{"--coverage", "--timeout-coefficient", "1", "--test-flags=-count=0"},
		returnError,
		"test count must be positive",
	)
}

func TestMainRejectsZeroTestCount(t *testing.T) {
	out := testMain(
		t,
		"../../example",
		[]string{"--test-flags=-count=0"},
		returnError,
		"test count must be positive",
	)
	assert.NotContains(t, out, "adaptive")
	assert.NotContains(t, out, "mutation score")
}

func TestMainFlagSwallowsTarget(t *testing.T) {
	root := t.TempDir()

	t.Run("wildcard pattern ./...", func(t *testing.T) {
		out := testMain(
			t,
			root,
			[]string{"--baseline", "./..."},
			returnError,
			`flag "--baseline" consumed "./..." as its argument`,
		)
		assert.Contains(t, out, `leaving no targets`)
		assert.Contains(t, out, `Use "--baseline=<value>" or pass targets after the flag value`)
	})

	t.Run("relative path ./mathutil", func(t *testing.T) {
		out := testMain(
			t,
			root,
			[]string{"--baseline", "./mathutil"},
			returnError,
			`flag "--baseline" consumed "./mathutil" as its argument`,
		)
		assert.Contains(t, out, `leaving no targets`)
	})

	t.Run("existing directory name", func(t *testing.T) {
		pkgDir := filepath.Join(root, "mathutil")
		require.NoError(t, os.Mkdir(pkgDir, 0755))
		out := testMain(
			t,
			root,
			[]string{"--baseline", "mathutil"},
			returnError,
			`flag "--baseline" consumed "mathutil" as its argument`,
		)
		assert.Contains(t, out, `leaving no targets`)
	})

	t.Run("config flag swallowing target", func(t *testing.T) {
		pkgDir := filepath.Join(root, "mathutil")
		require.NoError(t, os.MkdirAll(pkgDir, 0755))
		out := testMain(
			t,
			root,
			[]string{"--config", "./mathutil"},
			returnError,
			`flag "--config" consumed "./mathutil" as its argument`,
		)
		assert.Contains(t, out, `leaving no targets`)
	})

	t.Run("match flag swallowing pattern", func(t *testing.T) {
		out := testMain(
			t,
			root,
			[]string{"--match", "./..."},
			returnError,
			`flag "--match" consumed "./..." as its argument`,
		)
		assert.Contains(t, out, `leaving no targets`)
	})
}

func TestIsTargetLike(t *testing.T) {
	tmp := t.TempDir()
	existingDir := filepath.Join(tmp, "subdir")
	require.NoError(t, os.Mkdir(existingDir, 0755))

	existingFile := filepath.Join(tmp, "mutago.yml")
	require.NoError(t, os.WriteFile(existingFile, []byte(""), 0644))

	existingGoFile := filepath.Join(tmp, "main.go")
	require.NoError(t, os.WriteFile(existingGoFile, []byte("package main"), 0644))

	assert.False(t, isTargetLike(""))
	assert.False(t, isTargetLike("-short"))
	assert.False(t, isTargetLike("--baseline"))
	assert.True(t, isTargetLike("./..."))
	assert.True(t, isTargetLike("..."))
	assert.True(t, isTargetLike("foo/..."))
	assert.True(t, isTargetLike(existingDir))
	assert.True(t, isTargetLike(existingGoFile))
	assert.True(t, isTargetLike("main.go"))
	assert.True(t, isTargetLike("./mathutil"))
	assert.True(t, isTargetLike("../sibling"))
	assert.False(t, isTargetLike(existingFile))
	assert.False(t, isTargetLike("mutago-baseline.json"))
	assert.False(t, isTargetLike("./mutago-baseline.json"))
	assert.False(t, isTargetLike("mutago.yml"))
	assert.False(t, isTargetLike("./mutago.yml"))
	assert.False(t, isTargetLike("10"))
	assert.False(t, isTargetLike("origin/main"))
}

func TestMainTestFailureMentioningSignalKilledIsAKill(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/signalfailure\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "add.go"), `package signalfailure

func Add(a, b int) int { return a + b }
`)
	writeFixtureFile(t, filepath.Join(root, "add_test.go"), `package signalfailure

import (
	"fmt"
	"testing"
)

func TestAdd(t *testing.T) {
	if Add(3, 4) != 7 {
		fmt.Print("diagnostic: ")
		t.Fatal("compile coverage test binary: signal: killed")
	}
}
`)
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators: [arithmetic/base]\n")

	args := []string{"--workers=1", "--exec-timeout=15", "--debug", "--config", "mutago.yml", "./"}
	output := testMain(t, root, args, returnOk, "KILLED")
	assert.Contains(t, output, "diagnostic: --- FAIL: TestAdd")
	assert.Contains(t, output, "mutation score")
}

func TestMainCoverageFailureStopsMutationRun(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/coveragefailure\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "value.go"), `package coveragefailure

func Value() int { return 1 }
`)
	writeFixtureFile(t, filepath.Join(root, "value_test.go"), `package coveragefailure

import "testing"

func TestValue(t *testing.T) {
	_ = Value()
	t.Fatal("clean test failure")
}
`)
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - numbers/incrementer\n")

	testMain(
		t,
		root,
		[]string{"--coverage", "--config", "mutago.yml", "value.go"},
		returnError,
		"coverage test failed",
	)
}

func TestMainCoverageTimeoutFailsFast(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/coveragetimeout\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "value.go"), `package coveragetimeout

func Value() int { return 1 }
`)
	writeFixtureFile(t, filepath.Join(root, "value_test.go"), `package coveragetimeout

import (
	"testing"
	"time"
)

func TestValue(t *testing.T) {
	time.Sleep(2 * time.Second)
	_ = Value()
}
`)
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - numbers/incrementer\n")

	out := testMain(
		t,
		root,
		[]string{"--exec-timeout", "1", "--coverage", "--config", "mutago.yml", "value.go"},
		returnError,
		"coverage test failed",
	)
	assert.Contains(t, out, "panic: test timed out")
}

func TestMainPerTestFlag(t *testing.T) {
	// --per-test builds a per-test coverage map and runs only covering tests
	// for each mutation. Results must be identical to running without --per-test.
	testMain(
		t,
		"../../example",
		[]string{"--exec-timeout", "5", "--coverage", "--per-test"},
		returnOk,
		"mutation score",
	)
}

func TestMainPerTestRecursiveKeepsSubpackageTests(t *testing.T) {
	// Only a subpackage test checks Double; the root test merely calls it.
	// With --test-recursive the per-test filter must keep the subpackage test
	// eligible, so every mutant is killed as in an unfiltered recursive run (#250).
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, "sub"), 0755))
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/rec\n\ngo 1.22\n")
	writeFixtureFile(t, filepath.Join(root, "rec.go"), "package rec\n\nfunc Double(x int) int {\n\treturn x * 2\n}\n")
	writeFixtureFile(t, filepath.Join(root, "rec_test.go"), "package rec\n\nimport \"testing\"\n\nfunc TestTouch(t *testing.T) { _ = Double(1) }\n")
	writeFixtureFile(t, filepath.Join(root, "sub", "sub.go"), "package sub\n")
	writeFixtureFile(t, filepath.Join(root, "sub", "sub_test.go"), "package sub\n\nimport (\n\t\"testing\"\n\n\t\"example.com/rec\"\n)\n\nfunc TestDouble(t *testing.T) {\n\tif rec.Double(3) != 6 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n")

	out := testMain(
		t,
		root,
		[]string{"--workers", "1", "--exec-timeout", "30", "--coverage", "--per-test", "--test-recursive", "--min-msi", "100", "."},
		returnOk,
		"mutation score",
	)
	assert.NotContains(t, out, "ESCAPED")
}

func TestMainPerTestRecursiveKeepsTestsForCollidingPackagePaths(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"a/b_c", "a_b/c"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, dir), 0o755))
	}
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/collision\n\ngo 1.22\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(root, "value.go"), "package collision\n\nfunc Value() int {\n\treturn 1\n}\n")
	writeFixtureFile(t, filepath.Join(root, "value_test.go"), "package collision\n\nimport \"testing\"\n\nfunc TestRoot(t *testing.T) {}\n")
	writeFixtureFile(t, filepath.Join(root, "a", "b_c", "package.go"), "package bc\n")
	writeFixtureFile(t, filepath.Join(root, "a", "b_c", "package_test.go"), `package bc
import (
	"testing"
	"example.com/collision"
)
func TestKiller(t *testing.T) {
	if collision.Value() != 1 { t.Fatal("Value changed") }
}
`)
	writeFixtureFile(t, filepath.Join(root, "a_b", "c", "package.go"), "package c\n")
	writeFixtureFile(t, filepath.Join(root, "a_b", "c", "package_test.go"), `package c
import (
	"testing"
	"example.com/collision"
)
func TestObserver(t *testing.T) { _ = collision.Value() }
`)

	for _, perTest := range []bool{false, true} {
		t.Run(fmt.Sprintf("per-test=%t", perTest), func(t *testing.T) {
			args := []string{"--workers", "1", "--exec-timeout", "30", "--coverage", "--test-recursive", "--min-msi", "100", "--config", "mutago.yml"}
			if perTest {
				args = append(args, "--per-test")
			}
			out := testMain(t, root, append(args, "."), returnOk, "mutation score")
			assert.Contains(t, out, "KILLED")
			assert.NotContains(t, out, "ESCAPED")
		})
	}
}

func TestMainPerTestLostProfileFallsBackToFullSuite(t *testing.T) {
	// Only TestCheck checks Double, and it exits before writing a profile when
	// profiled alone. Its lost profile must not read as "covers nothing", or
	// the -run filter keeps only TestTouch and every mutant escapes (#306).
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/lost\n\ngo 1.22\n")
	writeFixtureFile(t, filepath.Join(root, "calc.go"), "package lost\n\nfunc Double(a int) int {\n\treturn a * 2\n}\n")
	writeFixtureFile(t, filepath.Join(root, "calc_test.go"), "package lost\n\nimport (\n\t\"flag\"\n\t\"os\"\n\t\"testing\"\n)\n\n"+
		"func TestTouch(t *testing.T) { _ = Double(3) }\n\n"+
		"func TestCheck(t *testing.T) {\n\tif Double(3) != 6 {\n\t\tt.Fatal(\"bad\")\n\t}\n"+
		"\tif flag.Lookup(\"test.run\").Value.String() == \"^TestCheck$\" {\n\t\tos.Exit(0)\n\t}\n}\n")

	out := testMain(
		t,
		root,
		[]string{"--workers", "1", "--exec-timeout", "30", "--coverage", "--per-test", "--verbose", "--min-msi", "100", "."},
		returnOk,
		"mutation score",
	)
	assert.Contains(t, out, "per-test profile for TestCheck")
	assert.NotContains(t, out, "ESCAPED")
}

func TestMainPerTestHonoursBuildTags(t *testing.T) {
	// Only a test behind a build tag checks Double; the untagged test merely
	// calls it. --test-flags=-tags=integration must reach the per-test test
	// listing too, or the -run filter drops the tagged test and every mutant
	// escapes (#275).
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/seamtags\n\ngo 1.22\n")
	writeFixtureFile(t, filepath.Join(root, "calc.go"), "package seamtags\n\nfunc Double(a int) int {\n\treturn a * 2\n}\n")
	writeFixtureFile(t, filepath.Join(root, "calc_test.go"), "package seamtags\n\nimport \"testing\"\n\nfunc TestUnit(t *testing.T) { _ = Double(3) }\n")
	writeFixtureFile(t, filepath.Join(root, "integ_test.go"), "//go:build integration\n\npackage seamtags\n\nimport \"testing\"\n\nfunc TestIntegration(t *testing.T) {\n\tif Double(3) != 6 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n")

	out := testMain(
		t,
		root,
		[]string{"--workers", "1", "--exec-timeout", "30", "--coverage", "--per-test", "--test-flags=-tags=integration", "--min-msi", "100", "."},
		returnOk,
		"mutation score",
	)
	assert.Contains(t, out, "(2 tests)")
	assert.NotContains(t, out, "ESCAPED")
}

func TestMainPerTestRunsInPackageDir(t *testing.T) {
	// Per-test profiling binaries must run in their own package directory with
	// a matching PWD, just like `go test`. Otherwise tests reading relative
	// testdata/ fail before covering the target and weaker tests mask mutants (#374).
	t.Run("single package from parent dir", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "calc", "testdata"), 0o755))
		writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/pkgdir\n\ngo 1.22\n")
		writeFixtureFile(t, filepath.Join(root, "calc", "testdata", "want"), "6\n")
		writeFixtureFile(t, filepath.Join(root, "calc", "calc.go"), "package calc\n\nfunc Double(x int) int {\n\treturn x * 2\n}\n")
		writeFixtureFile(t, filepath.Join(root, "calc", "calc_test.go"), `package calc

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestDouble(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if pwd := os.Getenv("PWD"); pwd != "" && pwd != wd {
		t.Fatalf("PWD = %q, want %q", pwd, wd)
	}
	want, err := os.ReadFile("testdata/want")
	if err != nil {
		t.Fatal(err)
	}
	if got := strconv.Itoa(Double(3)); got != strings.TrimSpace(string(want)) {
		t.Fatalf("Double(3) = %s, want %s", got, want)
	}
}

func TestDoubleRuns(t *testing.T) { _ = Double(1) }
`)
		for _, perTest := range []bool{false, true} {
			t.Run(fmt.Sprintf("per-test=%t", perTest), func(t *testing.T) {
				args := []string{"--workers", "1", "--exec-timeout", "30", "--coverage", "--min-msi", "100"}
				if perTest {
					args = append(args, "--per-test")
				}
				out := testMain(t, root, append(args, "./calc/"), returnOk, "mutation score")
				assert.Contains(t, out, "KILLED")
				assert.NotContains(t, out, "ESCAPED")
			})
		}
	})

	t.Run("recursive subpackages", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "rec", "sub", "testdata"), 0o755))
		writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/pkgdirrec\n\ngo 1.22\n")
		writeFixtureFile(t, filepath.Join(root, "rec", "rec.go"), "package rec\n\nfunc Double(x int) int {\n\treturn x * 2\n}\n")
		writeFixtureFile(t, filepath.Join(root, "rec", "rec_test.go"), "package rec\n\nimport \"testing\"\n\nfunc TestTouch(t *testing.T) { _ = Double(1) }\n")
		writeFixtureFile(t, filepath.Join(root, "rec", "sub", "testdata", "want"), "6\n")
		writeFixtureFile(t, filepath.Join(root, "rec", "sub", "sub.go"), "package sub\n")
		writeFixtureFile(t, filepath.Join(root, "rec", "sub", "sub_test.go"), `package sub

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"example.com/pkgdirrec/rec"
)

func TestDouble(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if pwd := os.Getenv("PWD"); pwd != "" && pwd != wd {
		t.Fatalf("PWD = %q, want %q", pwd, wd)
	}
	want, err := os.ReadFile("testdata/want")
	if err != nil {
		t.Fatal(err)
	}
	if got := strconv.Itoa(rec.Double(3)); got != strings.TrimSpace(string(want)) {
		t.Fatalf("Double(3) = %s, want %s", got, want)
	}
}
`)
		out := testMain(
			t,
			root,
			[]string{"--workers", "1", "--exec-timeout", "30", "--coverage", "--per-test", "--test-recursive", "--min-msi", "100", "./rec"},
			returnOk,
			"mutation score",
		)
		assert.Contains(t, out, "KILLED")
		assert.NotContains(t, out, "ESCAPED")
	})
}

func TestMainIgnoreSourceLinesFilterStatementMutationsByPosition(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/sourcefilter\n\ngo 1.22\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), `json_output: true
ignore_source_lines:
  - 'return 5'
  - 'y \+= 1'
enable_mutators:
  - statement/return
  - statement/remove
`)
	writeFixtureFile(t, filepath.Join(root, "example.go"), `package sourcefilter

func Fee(standard bool) int {
	if standard {
		return 3
	}
	return 5
}

func Bump(x int) int {
	y := 0
	if x > 0 {
		y += 1
		y += 2
	}
	return y
}
`)
	writeFixtureFile(t, filepath.Join(root, "example_test.go"), `package sourcefilter

import "testing"

func TestFee(t *testing.T) {
	if Fee(true) != 3 || Fee(false) != 5 {
		t.Fatal("wrong fee")
	}
}

func TestBump(t *testing.T) {
	if Bump(1) != 3 {
		t.Fatal("wrong bump")
	}
}
`)

	reportPath := filepath.Join(root, "report.json")
	previousReportFileName := models.ReportFileName
	models.ReportFileName = reportPath
	t.Cleanup(func() { models.ReportFileName = previousReportFileName })

	testMain(t, root, []string{"--workers", "1", "--exec-timeout", "30", "--config", "mutago.yml", "."}, returnOk, "mutation score")

	reportData, err := os.ReadFile(reportPath)
	require.NoError(t, err)
	var report models.Report
	require.NoError(t, json.Unmarshal(reportData, &report))

	mutants := append([]models.Mutant{}, report.Killed...)
	mutants = append(mutants, report.Escaped...)
	mutants = append(mutants, report.Skipped...)
	mutants = append(mutants, report.Errored...)
	mutants = append(mutants, report.NotCovered...)
	require.NotEmpty(t, mutants)

	sourceData, err := os.ReadFile(filepath.Join(root, "example.go"))
	require.NoError(t, err)
	sourceLines := strings.Split(string(sourceData), "\n")
	var keptReturn, keptAssignment bool
	for _, mutant := range mutants {
		line := mutant.Mutator.OriginalStartLine
		require.Greater(t, line, int64(0))
		require.LessOrEqual(t, line, int64(len(sourceLines)))
		sourceLine := strings.TrimSpace(sourceLines[line-1])

		switch mutant.Mutator.MutatorName {
		case "statement/return":
			assert.NotEqual(t, "return 5", sourceLine, "matching return line must not be mutated")
			if sourceLine == "return 3" {
				keptReturn = true
			}
		case "statement/remove":
			assert.NotEqual(t, "y += 1", sourceLine, "matching assignment line must not be mutated")
			if sourceLine == "y += 2" {
				keptAssignment = true
			}
		default:
			t.Errorf("unexpected mutator %q", mutant.Mutator.MutatorName)
		}
	}
	assert.True(t, keptReturn, "an unignored return in another block must still be mutated")
	assert.True(t, keptAssignment, "an unignored sibling assignment must still be mutated")
}

func TestMainDryRun(t *testing.T) {
	// --dry-run must exit 0 and report how many mutations would be generated
	// without writing any files or running any tests.
	testMain(
		t,
		"../../example",
		[]string{"--dry-run"},
		returnOk,
		"would be generated",
	)
}

func TestMainNoDiffs(t *testing.T) {
	// --no-diffs must complete normally without crashing; the summary line
	// confirms the run finished.
	testMain(
		t,
		"../../example",
		[]string{"--exec-timeout", "1", "--no-diffs"},
		returnOk,
		"mutation score",
	)
}

func TestMainNoDiffsReachesCustomExec(t *testing.T) {
	// --no-diffs must be forwarded to a custom exec command as
	// MUTATE_NO_DIFFS so the bundled scripts can suppress the diffs they
	// print themselves. Arbitrary custom scripts may ignore the variable;
	// mutago cannot filter their output.
	root, _ := adaptiveTimeoutFixture(t, "example.com/customnodiffs")
	script := filepath.Join(root, "ok.sh")
	log := filepath.Join(root, "script.log")
	writeFixtureFile(t, script, "#!/bin/sh\nprintf '%s\\n' \"$MUTATE_NO_DIFFS\" >> \""+log+"\"\n")
	require.NoError(t, os.Chmod(script, 0755))

	out := testMain(t, root, []string{"--workers=1", "--exec-timeout=10", "--no-diffs", "--exec=" + script, "--config=mutago.yml", "add.go"}, returnOk, "mutation score")
	assert.NotContains(t, out, "--- add.go")
	calls, err := os.ReadFile(log)
	require.NoError(t, err, "custom script must run")
	require.NotEmpty(t, calls)
	for _, call := range strings.Split(strings.TrimSpace(string(calls)), "\n") {
		assert.Equal(t, "true", call, "--no-diffs must reach the custom script as MUTATE_NO_DIFFS=true")
	}

	require.NoError(t, os.Remove(log))
	testMain(t, root, []string{"--workers=1", "--exec-timeout=10", "--exec=" + script, "--config=mutago.yml", "add.go"}, returnOk, "mutation score")
	calls, err = os.ReadFile(log)
	require.NoError(t, err)
	for _, call := range strings.Split(strings.TrimSpace(string(calls)), "\n") {
		assert.Equal(t, "false", call, "without --no-diffs the script must see MUTATE_NO_DIFFS=false")
	}
}

func TestMainOutputStatuses(t *testing.T) {
	// --output-statuses filters terminal output but must not affect the summary.
	testMain(
		t,
		"../../example",
		[]string{"--exec-timeout", "1", "--output-statuses", "k"},
		returnOk,
		"mutation score",
	)
}

func TestMainConfigDisableMutators(t *testing.T) {
	// disable_mutators in config silently drops the arithmetic category;
	// the run still completes and reports a mutation score.
	testMain(
		t,
		"../../example",
		[]string{"--exec-timeout", "1", "--config", "../testdata/configs/configDisableMutators.yml.test"},
		returnOk,
		"mutation score",
	)
}

func TestMainConfigEnableMutators(t *testing.T) {
	// enable_mutators allowlist restricts to branch/if only;
	// the run still completes and reports a mutation score.
	testMain(
		t,
		"../../example",
		[]string{"--exec-timeout", "1", "--config", "../testdata/configs/configEnableMutators.yml.test"},
		returnOk,
		"mutation score",
	)
}

func TestMainGenericsTypeUnionNoInternalError(t *testing.T) {
	// Regression test for: running mutago against a package that contains
	// a generics type union constraint (e.g. `*A | *B | *C` in an interface body)
	// previously produced "INTERNAL ERROR … expected ')', found '|'" because the
	// arithmetic/bitwise mutator treated the type-level | as a bitwise operator.
	parser.ClearPackageCache()

	saveStderr := os.Stderr
	saveStdout := os.Stdout
	saveCwd, err := os.Getwd()
	assert.Nil(t, err)

	r, w, err := os.Pipe()
	assert.Nil(t, err)

	os.Stderr = w
	os.Stdout = w
	assert.Nil(t, os.Chdir("../../testdata/genericsexample"))

	bufChannel := make(chan string)
	go func() {
		buf := new(bytes.Buffer)
		_, _ = io.Copy(buf, r)
		_ = r.Close()
		bufChannel <- buf.String()
	}()

	exitCode := mainCmd([]string{"--exec-timeout", "10"})

	assert.Nil(t, w.Close())
	os.Stderr = saveStderr
	os.Stdout = saveStdout
	assert.Nil(t, os.Chdir(saveCwd))

	out := <-bufChannel

	assert.Equal(t, returnOk, exitCode)
	assert.Contains(t, out, "mutation score")
	assert.NotContains(t, out, "INTERNAL ERROR")
}

func TestMainFloatDecrementNegativeLiteralNoInternalError(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/floatdecrement\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "jitter.go"), `package floatdecrement

func Jitter() float64 {
	return 1.0+(0.75-0.5)*0.5
}
`)
	writeFixtureFile(t, filepath.Join(root, "jitter_test.go"), `package floatdecrement

import "testing"

func TestJitter(t *testing.T) {
	if got := Jitter(); got != 1.125 {
		t.Fatalf("Jitter() = %v, want 1.125", got)
	}
}
`)

	out := testMain(t, root, []string{"--exec-timeout", "5"}, returnOk, "mutation score")
	assert.NotContains(t, out, "INTERNAL ERROR")
}

func TestMainRecoverClearDeferCompilesAndEscapesWhenUntested(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/repro\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - expression/recover-clear\n")
	writeFixtureFile(t, filepath.Join(root, "repro.go"), `package repro

func Safe() {
	defer recover()
}
`)
	writeFixtureFile(t, filepath.Join(root, "repro_test.go"), `package repro

import "testing"

func TestUnrelated(t *testing.T) {
}
`)

	out := testMain(t, root, []string{"--config", filepath.Join(root, "mutago.yml"), "--exec-timeout", "5"}, returnOk, "mutation score")
	assert.Contains(t, out, "ESCAPED")
	assert.NotContains(t, out, "KILLED")
	assert.Contains(t, out, "0 killed, 1 escaped")
}

func TestMainUnusedVariablesCompileAndDoNotFalseKill(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/repro\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), `enable_mutators:
  - statement/return
  - composite/field-clear
  - expression/remove
  - expression/error-guard
`)
	writeFixtureFile(t, filepath.Join(root, "repro.go"), `package repro

import "strings"

type P struct{ Name string }

func Ret(a int) int {
	b := a * 2
	return b
}

func Field(name string) P {
	n := strings.TrimSpace(name)
	return P{Name: n}
}

func ExprRemove(s string) bool {
	b := len(s) > 0
	return b && len(s) < 100
}

func Guard() error {
	err := check()
	if err != nil {
		return err
	}
	return nil
}

func GuardOnlyUse() {
	err := check()
	if err != nil {
		println("error happened")
	}
}

func check() error { return nil }
`)
	writeFixtureFile(t, filepath.Join(root, "repro_test.go"), `package repro

import "testing"

func TestUnrelated(t *testing.T) {
}
`)

	out := testMain(t, root, []string{"--config", filepath.Join(root, "mutago.yml"), "--exec-timeout", "5"}, returnOk, "mutation score")
	assert.NotContains(t, out, "KILLED")
}

func TestMainStatementReturnPreservesImportedPackageAlias(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/aliasbug\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(root, "alias.go"), `package aliasbug

import u "net/url"

func Value() u.URL {
	return u.URL{Scheme: "https", Host: "example"}
}
`)
	writeFixtureFile(t, filepath.Join(root, "alias_test.go"), `package aliasbug

import "testing"

func TestValue(t *testing.T) {
	got := Value()
	if got.Scheme != "https" || got.Host != "example" {
		t.Fatalf("Value() = %#v, want https://example", got)
	}
}
`)

	out := testMain(t, root, []string{
		"--debug",
		"--no-diffs",
		"--workers",
		"1",
		"--exec-timeout",
		"10",
		"--config",
		filepath.Join(root, "mutago.yml"),
		".",
	}, returnOk, "mutation score")
	assert.Contains(t, out, "KILLED")
	assert.NotContains(t, out, "undefined: url")
}

func TestMainTerminatingBranchMutantsCompileAndDoNotFalseKill(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/term\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), `enable_mutators:
  - branch/if
  - branch/else
  - branch/case
`)
	writeFixtureFile(t, filepath.Join(root, "t.go"), `package term

func IfElse(c bool) int {
	if c {
		return 1
	} else {
		return 2
	}
}

func Switch(n int) string {
	switch n {
	case 1:
		return "one"
	default:
		return "other"
	}
}
`)
	writeFixtureFile(t, filepath.Join(root, "t_test.go"), "package term\n")

	out := testMain(t, root, []string{"--config", filepath.Join(root, "mutago.yml"), "--exec-timeout", "5"}, returnOk, "mutation score")
	assert.Contains(t, out, "ESCAPED")
	assert.NotContains(t, out, "KILLED")
}

func TestMainStatementReturnAnnotationSuppression(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/suppress\n\ngo 1.26.5\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(root, "suppress.go"), `package suppress

// mutator-disable-regexp return.*regex statement/return
func Inc(x int) int {
	// mutator-disable-next-line *
	return x + 1
}

func Dec(x int) int {
	// mutator-disable-next-line statement/return
	return x - 1
}

func Special(x int) int {
	return x + 10 // regex
}

// mutator-disable-func
func FuncDisabled(x int) int {
	return x + 50
}

func Preserved(x int) int {
	return x + 100
}
`)
	writeFixtureFile(t, filepath.Join(root, "suppress_test.go"), `package suppress

import "testing"

func TestAll(t *testing.T) {
	if Inc(1) != 2 || Dec(2) != 1 || Special(5) != 15 || FuncDisabled(5) != 55 || Preserved(5) != 105 {
		t.Fatal("failed")
	}
}
`)

	out := testMain(
		t,
		root,
		[]string{"--dry-run", "--config", filepath.Join(root, "mutago.yml"), "."},
		returnOk,
		"1 mutation(s) would be generated",
	)
	assert.Contains(t, out, "statement/return: 1")
}

func setupSourceCleanup(t *testing.T, absRoot string) func() {
	t.Helper()
	preExistingTmp := make(map[string]bool)
	_ = filepath.Walk(absRoot, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(path, ".tmp") {
			preExistingTmp[path] = true
		}
		return nil
	})

	originalSources := make(map[string][]byte)
	_ = filepath.Walk(absRoot, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(path, ".go") {
			if content, readErr := os.ReadFile(path); readErr == nil {
				originalSources[path] = content
			}
		}
		return nil
	})

	cleanup := func() {
		_ = filepath.Walk(absRoot, func(path string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && strings.HasSuffix(path, ".tmp") && !preExistingTmp[path] {
				_ = os.Remove(path)
			}
			return nil
		})

		for path, origContent := range originalSources {
			curContent, readErr := os.ReadFile(path)
			if readErr != nil || !bytes.Equal(curContent, origContent) {
				_ = os.WriteFile(path, origContent, 0644)
			}
		}
	}
	t.Cleanup(cleanup)
	return cleanup
}

func testMain(t *testing.T, root string, exec []string, expectedExitCode int, contains string) string {
	// Clear the parser cache so each test loads files fresh from disk.
	// Without this, TestMainMatch's exec script (which writes to the original
	// file on disk) can leave the cache holding a stale AST for later tests.
	parser.ClearPackageCache()

	saveStderr := os.Stderr
	saveStdout := os.Stdout
	saveCwd, err := os.Getwd()
	assert.Nil(t, err)

	absRoot := root
	if !filepath.IsAbs(absRoot) {
		absRoot = filepath.Join(saveCwd, root)
	}

	defer setupSourceCleanup(t, absRoot)()

	r, w, err := os.Pipe()
	assert.Nil(t, err)

	os.Stderr = w
	os.Stdout = w
	assert.Nil(t, os.Chdir(root))

	bufChannel := make(chan string)

	go func() {
		buf := new(bytes.Buffer)
		_, err = io.Copy(buf, r)
		assert.Nil(t, err)
		assert.Nil(t, r.Close())

		bufChannel <- buf.String()
	}()

	exitCode := mainCmd(exec)

	assert.Nil(t, w.Close())

	os.Stderr = saveStderr
	os.Stdout = saveStdout
	assert.Nil(t, os.Chdir(saveCwd))

	out := <-bufChannel

	assert.Equal(t, expectedExitCode, exitCode)
	assert.Contains(t, out, contains)
	return out
}

// TestMainMutantIDsIgnoreTargetSpelling covers #248: a survivor accepted from a
// package run, and an ID copied from the agentic report, must match the same
// mutant however the file target is spelled and from whichever module
// directory mutago runs.
func TestMainMutantIDsIgnoreTargetSpelling(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	pkgDir := filepath.Join(root, "internal", "store")
	require.NoError(t, os.MkdirAll(pkgDir, 0o755))
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/spelling\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - statement/return\n")
	writeFixtureFile(t, filepath.Join(pkgDir, "store.go"), "package store\n\nfunc Value() int {\n\treturn 42\n}\n")
	writeFixtureFile(t, filepath.Join(pkgDir, "other.go"), "package store\n\nfunc Other() int {\n\treturn 7\n}\n")
	writeFixtureFile(t, filepath.Join(pkgDir, "store_test.go"), "package store\n")
	writeFixtureFile(t, filepath.Join(pkgDir, "other_test.go"), "package store\n")

	agenticPath := filepath.Join(root, "mutago-agentic.json")
	previousAgentic := models.ReportAgenticJSONFileName
	models.ReportAgenticJSONFileName = agenticPath
	t.Cleanup(func() { models.ReportAgenticJSONFileName = previousAgentic })

	baselinePath := filepath.Join(root, "mutago-baseline.json")
	common := []string{"--workers", "1", "--exec-timeout", "5", "--config", filepath.Join(root, "mutago.yml"), "--baseline", baselinePath}

	testMain(t, root, append([]string{"--update-baseline"}, append(common, "./internal/store")...), returnOk, "")
	testMain(t, root, append([]string{"--logger-agentic-json"}, append(common, "./internal/store")...), returnOk, "mutation score")

	var agentic struct {
		Mutants []struct {
			ID   string `json:"id"`
			File string `json:"file"`
		} `json:"mutants"`
	}
	data, err := os.ReadFile(agenticPath)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &agentic))
	require.Len(t, agentic.Mutants, 2, "fixture must yield one survivor per source file")
	storeID := ""
	for _, m := range agentic.Mutants {
		if m.File == "internal/store/store.go" {
			storeID = m.ID
		}
	}
	require.NotEmpty(t, storeID, "agentic report must name internal/store/store.go canonically")

	spellings := []struct{ dir, target string }{
		{root, "./internal/store/store.go"},
		{root, "internal/store/store.go"},
		{root, filepath.Join(pkgDir, "store.go")},
		{root, "./internal/store"},
		{pkgDir, "store.go"},
		{pkgDir, "./store.go"},
		{pkgDir, "."},
	}
	for _, s := range spellings {
		t.Run(s.target+" from "+filepath.Base(s.dir), func(t *testing.T) {
			testMain(t, s.dir, append([]string{"--fail-on-escaped"}, append(common, s.target)...), returnOk, "mutation score")

			out := testMain(t, s.dir, append([]string{"--run-mutant-id", storeID}, append(common, s.target)...), returnOk, "ESCAPED")
			assert.Contains(t, out, "store.go")
			assert.NotContains(t, out, "other.go")
		})
	}
}

// TestMainBaselineSeparatesSameTextMutants covers #274: an accepted escape must
// not also accept a mutant with identical text elsewhere in the same file.
func TestMainBaselineSeparatesSameTextMutants(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/sametext\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - arithmetic/base\n")
	calc := "package sametext\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc Sum(a, b int) int {\n\treturn a + b\n}\n"
	writeFixtureFile(t, filepath.Join(root, "calc.go"), calc)
	writeFixtureFile(t, filepath.Join(root, "calc_test.go"), "package sametext\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"wrong\")\n\t}\n}\n")

	baselinePath := filepath.Join(root, "mutago-baseline.json")
	common := []string{"--workers", "1", "--exec-timeout", "30", "--config", "mutago.yml", "--baseline", baselinePath}
	testMain(t, root, append([]string{"--update-baseline"}, append(common, ".")...), returnOk, "")
	testMain(t, root, append([]string{"--fail-on-escaped"}, append(common, ".")...), returnOk, "mutation score")

	writeFixtureFile(t, filepath.Join(root, "calc.go"), calc+"\nfunc Plus(a, b int) int {\n\treturn a + b\n}\n")
	testMain(t, root, append([]string{"--fail-on-escaped"}, append(common, ".")...), returnMsiThresholdNotMet, "1 new mutant(s) escaped")

	testMain(t, root, append([]string{"--update-baseline"}, append(common, ".")...), returnOk, "")
	bl, err := baseline.Load(baselinePath)
	require.NoError(t, err)
	require.Len(t, bl.Mutants, 2)
	assert.Len(t, bl.IDSet(), len(bl.Mutants), "each escape needs its own baseline ID")

	plusID := bl.Mutants[1].ID
	out := testMain(t, root, append([]string{"--run-mutant-id", plusID}, append(common, ".")...), returnOk, "ESCAPED")
	assert.Contains(t, out, "calc.go:12")
	assert.NotContains(t, out, "calc.go:8")
	assert.NotContains(t, out, "calc.go:4")

	// --match drops the earlier same-text mutants; Plus must keep its ID.
	matchPath := filepath.Join(root, "match-baseline.json")
	testMain(t, root, []string{"--update-baseline", "--match", "Plus", "--workers", "1", "--exec-timeout", "30", "--config", "mutago.yml", "--baseline", matchPath, "."}, returnOk, "")
	matched, err := baseline.Load(matchPath)
	require.NoError(t, err)
	require.Len(t, matched.Mutants, 1)
	assert.Equal(t, plusID, matched.Mutants[0].ID)
}

// writeOutsideModuleFixture lays out a module under parent/mod with two
// arithmetic/base mutants: Add's is killed by its test and Sub's escapes.
func writeOutsideModuleFixture(t *testing.T) (parent, mod, config string) {
	t.Helper()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	mod = filepath.Join(parent, "mod")
	require.NoError(t, os.MkdirAll(mod, 0o755))
	writeFixtureFile(t, filepath.Join(mod, "go.mod"), "module example.com/outside\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(mod, "add.go"), "package outside\n\nfunc Add(a, b int) int { return a + b }\n\nfunc Sub(a, b int) int { return a - b }\n")
	writeFixtureFile(t, filepath.Join(mod, "add_test.go"), "package outside\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n")
	config = filepath.Join(parent, "mutago.yml")
	writeFixtureFile(t, config, "enable_mutators:\n  - arithmetic/base\n")
	return parent, mod, config
}

// TestMainOutsideTargetModule covers #287: mutants are tested with their own
// package's tests whichever directory mutago runs from. Testing the wrong
// package kills or skips both mutants, or lets both escape.
func TestMainOutsideTargetModule(t *testing.T) {
	parent, mod, config := writeOutsideModuleFixture(t)
	other := filepath.Join(parent, "other")
	require.NoError(t, os.MkdirAll(other, 0o755))
	writeFixtureFile(t, filepath.Join(other, "go.mod"), "module example.com/other\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(other, "other.go"), "package other\n")

	runs := []struct{ name, dir, target string }{
		{"inside module", mod, "."},
		{"from non-module parent", parent, "./mod"},
		{"from unrelated module", other, mod},
		{"file target from unrelated module", other, filepath.Join(mod, "add.go")},
	}
	for _, r := range runs {
		t.Run(r.name, func(t *testing.T) {
			testMain(t, r.dir, []string{"--workers", "1", "--exec-timeout", "30", "--config", config, r.target}, returnOk, "(1 killed, 1 escaped, 0 errored, 0 not covered, 0 skipped, 2 total)")
		})
	}

	t.Run("from non-module parent through a symlink", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "link")
		require.NoError(t, os.Symlink(parent, link))
		t.Setenv("PWD", link)
		testMain(t, link, []string{"--workers", "1", "--exec-timeout", "30", "--config", config, "./mod"}, returnOk, "(1 killed, 1 escaped, 0 errored, 0 not covered, 0 skipped, 2 total)")
	})
}

// TestMainCoverageInGoWorkWorkspace covers #352: in a go.work workspace
// with a second module, --coverage must classify mutants exactly as it does
// with the workspace off, and --fail-on-escaped must exit 4 when one escapes.
func TestMainCoverageInGoWorkWorkspace(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/repro\n\ngo 1.26.6\n")
	limitsDir := filepath.Join(root, "limits")
	require.NoError(t, os.MkdirAll(limitsDir, 0o755))
	writeFixtureFile(t, filepath.Join(limitsDir, "limits.go"), `package limits

// Clamp returns v limited to the range from lo to hi.
func Clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
`)
	writeFixtureFile(t, filepath.Join(limitsDir, "limits_test.go"), `package limits

import "testing"

func TestClampRaisesALowValue(t *testing.T) {
	if got := Clamp(-1, 0, 10); got != 0 {
		t.Errorf("Clamp(-1, 0, 10) = %d, want 0", got)
	}
}
`)
	toolsDir := filepath.Join(root, "tools")
	require.NoError(t, os.MkdirAll(toolsDir, 0o755))
	writeFixtureFile(t, filepath.Join(toolsDir, "go.mod"), "module example.com/repro/tools\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(toolsDir, "tools.go"), "package tools\n")
	writeFixtureFile(t, filepath.Join(root, "go.work"), "go 1.26.6\n\nuse (\n\t.\n\t./tools\n)\n")

	common := []string{"--coverage", "--fail-on-escaped", "--workers", "1", "--exec-timeout", "30", "./limits"}
	workspaceOut := testMain(t, root, common, returnMsiThresholdNotMet, "ESCAPED")
	assert.Contains(t, workspaceOut, "KILLED")
	assert.Contains(t, workspaceOut, "mutation score")

	t.Setenv("GOWORK", "off")
	noWorkspaceOut := testMain(t, root, common, returnMsiThresholdNotMet, "ESCAPED")
	assert.Contains(t, noWorkspaceOut, "KILLED")

	scoreLine := func(out string) string {
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, "The mutation score is") {
				return line
			}
		}
		return ""
	}
	assert.NotEmpty(t, scoreLine(workspaceOut))
	assert.Equal(t, scoreLine(noWorkspaceOut), scoreLine(workspaceOut), "workspace and GOWORK=off must classify mutants identically")
}

// TestMainTargetOutsideAnyModuleIsToolError covers #287: when no module holds
// the target, mutago cannot test its package and must not report a score.
func TestMainTargetOutsideAnyModuleIsToolError(t *testing.T) {
	parent, mod, config := writeOutsideModuleFixture(t)
	require.NoError(t, os.Remove(filepath.Join(mod, "go.mod")))

	out := testMain(t, parent, []string{"--workers", "1", "--exec-timeout", "30", "--config", config, "--min-msi", "80", "./mod"}, returnError, "not inside a Go module")
	assert.NotContains(t, out, "mutation score")
}
