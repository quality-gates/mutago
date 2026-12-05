package engine

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/quality-gates/mutago/v2/internal/models"
)

func TestRunnerPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, command                       string
		mode                                runMode
		coverage                            bool
		workers                             int
		wantWorkers                         int
		baseline, goTest, adaptive, perTest bool
		warnings                            []string
	}{
		{name: "builtin", mode: modeExecute, workers: 4, wantWorkers: 4, baseline: true, goTest: true, adaptive: true, perTest: true},
		{name: "whitespace", command: " \t\n", mode: modeExecute, wantWorkers: runtime.NumCPU(), baseline: true, goTest: true, adaptive: true, perTest: true},
		{name: "builtin coverage", mode: modeExecute, coverage: true, workers: 2, wantWorkers: 2, goTest: true, adaptive: true, perTest: true},
		{name: "custom", command: " sh ok.sh ", mode: modeExecute, workers: 4, wantWorkers: 1, warnings: []string{"--per-test", "--timeout-coefficient", "--test-flags"}},
		{name: "custom coverage", command: "sh ok.sh", mode: modeExecute, coverage: true, wantWorkers: 1, goTest: true, warnings: []string{"--per-test", "--timeout-coefficient"}},
		{name: "dry builtin", mode: modeDryRun, coverage: true, workers: 3, wantWorkers: 3},
		{name: "generate builtin", mode: modeGenerate, coverage: true, workers: 3, wantWorkers: 3},
		{name: "dry custom", command: "sh ok.sh", mode: modeDryRun, coverage: true, workers: 3, wantWorkers: 1},
		{name: "generate custom", command: "sh ok.sh", mode: modeGenerate, coverage: true, workers: 3, wantWorkers: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := &models.Options{}
			opts.Exec.Exec = tc.command
			opts.Exec.Coverage = tc.coverage
			opts.Exec.TestFlags = "-tags=integ -count=2"
			opts.Exec.PerTest = true
			opts.Exec.TimeoutCoefficient = 3
			opts.General.Workers = tc.workers
			r, warnings := resolveRunner(opts, tc.mode)
			if r.workers != tc.wantWorkers || r.baseline != tc.baseline || r.goTest != tc.goTest || r.adaptive != tc.adaptive || r.perTest != tc.perTest {
				t.Fatalf("unexpected capabilities: %+v", r)
			}
			if r.coverage != (tc.coverage && tc.mode == modeExecute) {
				t.Fatalf("unexpected coverage: %v", r.coverage)
			}
			if !reflect.DeepEqual(r.testFlags, []string{"-tags=integ", "-count=2"}) {
				t.Fatalf("Go test flags lost: %v", r.testFlags)
			}
			if len(warnings) != len(tc.warnings) {
				t.Fatalf("warnings = %v, want %v", warnings, tc.warnings)
			}
			for i, flag := range tc.warnings {
				if !strings.Contains(warnings[i], flag) {
					t.Errorf("warning %q does not name %s", warnings[i], flag)
				}
			}
		})
	}
}

func TestRunnerValidateTestCount(t *testing.T) {
	zeroSpellings := [][]string{
		{"-count=0"}, {"-count", "0"}, {"--count=0"}, {"--count", "0"},
		{"-test.count=0"}, {"-test.count", "0"}, {"--test.count=0"},
	}
	for _, flags := range zeroSpellings {
		opts := &models.Options{}
		opts.Exec.TestFlags = strings.Join(flags, " ")
		r, _ := resolveRunner(opts, modeExecute)
		err := r.validateTestCount()
		if err == nil {
			t.Errorf("flags %q: expected error in non-adaptive go test run, got nil", flags)
			continue
		}
		if !strings.Contains(err.Error(), "0") || !strings.Contains(strings.ToLower(err.Error()), "count") {
			t.Errorf("flags %q: error %q must name the test count and value", flags, err)
		}
		if strings.Contains(strings.ToLower(err.Error()), "adaptive") {
			t.Errorf("flags %q: non-adaptive error %q must not mention adaptive timeout", flags, err)
		}
	}

	// Positive, missing, and non-numeric counts keep today's behaviour: the
	// latter two are left for go test to report with its own parse error.
	for _, flags := range [][]string{{"--count=1"}, {"-count=2"}, {"-test.count=3"}, {}, {"-count"}, {"-count=abc"}, {"-test.count=xyz"}} {
		opts := &models.Options{}
		opts.Exec.TestFlags = strings.Join(flags, " ")
		r, _ := resolveRunner(opts, modeExecute)
		if err := r.validateTestCount(); err != nil {
			t.Errorf("flags %q: expected no error, got %v", flags, err)
		}
	}

	// Adaptive runs still reject a zero count.
	opts := &models.Options{}
	opts.Exec.TestFlags = "-count=0"
	opts.Exec.TimeoutCoefficient = 3
	r, _ := resolveRunner(opts, modeExecute)
	if err := r.validateTestCount(); err == nil {
		t.Error("adaptive run with -count=0: expected error, got nil")
	}

	// Runs whose flags never reach go test keep today's behaviour.
	for _, tc := range []struct {
		name     string
		command  string
		mode     runMode
		coverage bool
	}{
		{name: "dry-run", mode: modeDryRun, coverage: true},
		{name: "no-exec", mode: modeGenerate, coverage: true},
		{name: "custom without coverage", command: "sh ok.sh", mode: modeExecute},
	} {
		opts := &models.Options{}
		opts.Exec.Exec = tc.command
		opts.Exec.TestFlags = "-count=0"
		opts.Exec.Coverage = tc.coverage
		r, _ := resolveRunner(opts, tc.mode)
		if err := r.validateTestCount(); err != nil {
			t.Errorf("%s with -count=0: expected no error, got %v", tc.name, err)
		}
	}

	// Coverage preparation does reach go test, even for a custom command.
	opts = &models.Options{}
	opts.Exec.Exec = "sh ok.sh"
	opts.Exec.TestFlags = "-count=0"
	opts.Exec.Coverage = true
	r, _ = resolveRunner(opts, modeExecute)
	if err := r.validateTestCount(); err == nil {
		t.Error("custom with coverage and -count=0: expected error, got nil")
	}
}

func TestRunnerDefaultCapabilities(t *testing.T) {
	for _, command := range []string{"", "sh ok.sh"} {
		opts := &models.Options{}
		opts.Exec.Exec = command
		r, warnings := resolveRunner(opts, modeExecute)
		if r.adaptive || r.perTest || len(warnings) != 0 {
			t.Fatalf("unrequested capabilities or warnings: %+v, %v", r, warnings)
		}
		if err := r.validateTestCount(); err != nil {
			t.Fatal(err)
		}
	}
}
