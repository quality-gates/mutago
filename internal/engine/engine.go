package engine

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/printer"
	"go/scanner"
	"go/token"
	"go/types"
	"hash"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/quality-gates/mutago/v2"
	"github.com/quality-gates/mutago/v2/astutil"
	"github.com/quality-gates/mutago/v2/internal/annotation"
	"github.com/quality-gates/mutago/v2/internal/baseline"
	"github.com/quality-gates/mutago/v2/internal/console"
	"github.com/quality-gates/mutago/v2/internal/coverage"
	"github.com/quality-gates/mutago/v2/internal/filter"
	"github.com/quality-gates/mutago/v2/internal/gitdiff"
	"github.com/quality-gates/mutago/v2/internal/importing"
	"github.com/quality-gates/mutago/v2/internal/models"
	"github.com/quality-gates/mutago/v2/internal/parser"
	"github.com/quality-gates/mutago/v2/internal/reportmaker"
	"github.com/quality-gates/mutago/v2/mutator"
)

const (
	returnOk                       = 0
	returnError                    = 3
	returnMsiThresholdNotMet       = 4
	adaptiveBaselineTimeoutSeconds = 300
)

// Engine orchestrates the mutation testing lifecycle.
type Engine struct {
	// Stdout is the writer for engine output. Writes during Run are serialized.
	Stdout io.Writer
	// Stderr is the writer for engine diagnostics. Writes during Run are serialized.
	Stderr io.Writer
	// Listener receives mutant results and progress during Run. When nil,
	// a console.TerminalReporter writes them to Stdout and Stderr.
	Listener models.RunListener
}

type synchronizedWriter struct {
	mu     *sync.Mutex
	writer io.Writer
}

func (w *synchronizedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(p)
}

func synchronizedWriters(stdout, stderr io.Writer) (io.Writer, io.Writer) {
	mu := &sync.Mutex{}
	return &synchronizedWriter{mu: mu, writer: stdout}, &synchronizedWriter{mu: mu, writer: stderr}
}

// Result holds the final status of a mutation run.
type Result struct {
	Report   *models.Report
	ExitCode int
}

type mutatorItem struct {
	Name    string
	Mutator mutator.Mutator
}

type execConfig struct {
	numWorkers     int
	runner         runnerPolicy
	extraTestFlags []string
	importPaths    *importPaths
	// goDir is the directory go commands run in (see goWorkDir).
	goDir string
	// mode is what the run does with each admitted mutant.
	mode runMode
}

type mutationRun struct {
	ctx              context.Context
	opts             *models.Options
	mutators         []mutatorItem
	scope            *mutantScope
	sink             mutantSink
	tmpDir           string
	exec             execConfig
	report           *models.Report
	results          *completedResults
	mu               *sync.Mutex
	modulePath       string
	roots            sourceRoots
	stdout           io.Writer
	stderr           io.Writer
	runMutantIDFound *atomic.Bool
}

// jobOutput is where a worker writes console output for one mutation.
type jobOutput struct {
	stdout io.Writer
	stderr io.Writer
}

type execJob struct {
	ctx            context.Context
	opts           *models.Options
	pkg            *types.Package
	test           goTestTarget
	mutant         models.Mutant
	covScope       jobCoverageScope
	runner         runnerPolicy
	perTestProf    *coverage.PerTestProfile
	extraTestFlags []string
	tmpDir         string
	out            jobOutput
	source         mutationSource
}

type jobCoverageScope struct {
	profile          *coverage.Profile
	packageLevelDecl bool
	anchor           coverageAnchor
}

type coverageAnchor struct {
	file             string
	relFile          string
	rawLine          int
	line             int
	directiveShifted bool
}

type mutationSource struct {
	originalFile string
	mutationFile string
	absFile      string
	relFile      string
	moduleRoot   string
	original     []byte
	edit         mutationEdit
}

type fileContext struct {
	pkg            *types.Package
	testPkg        string
	info           *types.Info
	fset           *token.FileSet
	src            ast.Node
	sourceFile     string
	mutatedFile    string
	absFile        string
	coverProfile   *coverage.Profile
	perTestProf    *coverage.PerTestProfile
	filters        []filter.NodeFilter
	originalSource []byte
	// identities maps mutator name to the stable IDs of its edits in this
	// file, keyed by mutationEdit.key. See mutantIdentities.
	identities  map[string]map[editKey]string
	clauseHeads clauseHeads
}

// Run executes the mutation testing lifecycle based on options and baseline.
func (e *Engine) Run(ctx context.Context, opts *models.Options, bl *baseline.File) (Result, error) {
	return e.RunResolved(ctx, opts, bl, importing.ResolveTargets(opts.Remaining.Targets, opts))
}

// RunResolved executes a mutation run using targets discovered by the caller.
func (e *Engine) RunResolved(ctx context.Context, opts *models.Options, bl *baseline.File, targets importing.ResolvedTargets) (Result, error) {
	e.initDefaults()
	baselineSnapshot := baseline.Capture(bl)
	stdout, stderr := synchronizedWriters(e.Stdout, e.Stderr)
	listener := e.Listener
	if listener == nil {
		listener = console.NewTerminalReporter(opts, stdout, stderr, console.IsTerminal(e.Stderr))
	}
	runEngine := &Engine{Stdout: stdout, Stderr: stderr, Listener: listener}
	setup, err := runEngine.validateAndInitRun(ctx, opts, targets)
	if err != nil {
		return Result{ExitCode: returnError}, err
	}
	if setup.run == nil {
		return Result{ExitCode: returnError}, nil
	}
	return setup.execute(baselineSnapshot)
}

// execute owns the initialized run from baseline checks through finalization.
// Every exit closes the setup, including failures before discovery starts.
func (setup *runSetup) execute(baselineSnapshot baseline.Snapshot) (Result, error) {
	defer setup.close()
	run, pkgs := setup.run, setup.pkgs
	ctx, opts := run.ctx, run.opts
	report := run.report
	if exitCode := runBaselineChecks(ctx, run.stderr, opts, pkgs, run.exec); exitCode != 0 {
		return Result{Report: report, ExitCode: exitCode}, ctx.Err()
	}

	coverageProfiles, err := configureAdaptiveTimeoutAndCoverage(opts, pkgs, run)
	if err != nil {
		return Result{Report: report, ExitCode: returnError}, err
	}

	loopCode := mutateAll(run, pkgs, coverageProfiles)

	setup.close()

	if loopCode != returnOk {
		return Result{Report: report, ExitCode: loopCode}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return Result{Report: report, ExitCode: returnError}, err
	}

	return Result{Report: report, ExitCode: run.sink.finish(run, baselineSnapshot)}, nil
}

func (setup *runSetup) close() {
	setup.closed.Do(func() {
		run := setup.run
		if !run.exec.mode.materializes() {
			return
		}
		if setup.execution != nil {
			setup.execution.stop()
			run.results.summarize(run.report)
		}
		removeTmpDir(run.stderr, run.opts, run.tmpDir)
	})
}

func (e *Engine) initDefaults() {
	if e.Stdout == nil {
		e.Stdout = os.Stdout
	}
	if e.Stderr == nil {
		e.Stderr = os.Stderr
	}
}

type runSetup struct {
	run       *mutationRun
	pkgs      []importing.Package
	execution *executionPool
	closed    sync.Once
}

func (e *Engine) validateAndInitRun(ctx context.Context, opts *models.Options, targets importing.ResolvedTargets) (*runSetup, error) {
	mode := resolveRunMode(opts)
	runner, warnings := resolveRunner(opts, mode)
	for _, warning := range warnings {
		fmt.Fprintf(e.Stderr, "Warning: %s\n", warning)
	}
	if err := runner.validateTestCount(); err != nil {
		return nil, err
	}
	return e.initRun(ctx, opts, mode, runner, targets)
}

func (e *Engine) initRun(ctx context.Context, opts *models.Options, mode runMode, runner runnerPolicy, targets importing.ResolvedTargets) (*runSetup, error) {
	files := targets.Files
	if len(files) == 0 {
		return nil, fmt.Errorf("Could not find any suitable Go source files")
	}

	mutationBlackList, err := loadBlacklist(opts.Files.Blacklist)
	if err != nil {
		return nil, err
	}

	gitChangedLines, err := loadGitDiffLines(opts)
	if err != nil {
		return nil, fmt.Errorf("Cannot load git diff: %w", err)
	}

	extraTestFlags := runner.testFlags
	goDir, err := loadTargetPackages(runner, files)
	if err != nil {
		return nil, err
	}

	pkgs := targets.Packages

	warnIgnoredSelectors(e.Stderr, opts)

	report := &models.Report{}
	results := &completedResults{listener: e.Listener}
	var reportMu sync.Mutex

	numWorkers := runner.workers
	console.Verbose(opts, "Running with %d parallel worker(s)", numWorkers)

	tmpDir, err := createTmpDir(opts, mode)
	if err != nil {
		return nil, err
	}

	var execution *executionPool
	runMutantIDFound := &atomic.Bool{}
	if mode.executes() {
		execution = startExecutionPool(numWorkers, results, tmpDir)
	}

	run := &mutationRun{
		ctx:      ctx,
		opts:     opts,
		mutators: buildActiveMutators(opts),
		scope:    newMutantScope(gitChangedLines, opts.Exec.RunMutantID, mutationBlackList),
		tmpDir:   tmpDir,
		exec: execConfig{
			numWorkers:     numWorkers,
			runner:         runner,
			extraTestFlags: extraTestFlags,
			importPaths:    newImportPaths(ctx, goDir, extraTestFlags),
			goDir:          goDir,
			mode:           mode,
		},
		report:           report,
		results:          results,
		mu:               &reportMu,
		modulePath:       detectModulePath(goDir),
		roots:            resolveSourceRoots(goDir),
		stdout:           e.Stdout,
		stderr:           e.Stderr,
		runMutantIDFound: runMutantIDFound,
	}
	run.sink = newMutantSink(run, execution)

	return &runSetup{
		run:       run,
		pkgs:      pkgs,
		execution: execution,
	}, nil
}

func createTmpDir(opts *models.Options, mode runMode) (string, error) {
	if !mode.materializes() {
		return "", nil
	}
	tmpDir, err := os.MkdirTemp("", "mutago-")
	if err != nil {
		return "", fmt.Errorf("Cannot create temp directory: %w", err)
	}
	console.Verbose(opts, "Save mutations into %q", tmpDir)
	return tmpDir, nil
}

func buildActiveMutators(opts *models.Options) []mutatorItem {
	enable, _ := mutator.ParseSelector(opts.Config.EnableMutators)
	disable, _ := mutator.ParseSelector(disablePatterns(opts))
	var mutators []mutatorItem
	for _, name := range mutator.List() {
		if len(opts.Config.EnableMutators) > 0 && !enable.Matches(name) {
			continue
		}
		if disable.Matches(name) {
			continue
		}
		console.Verbose(opts, "Enable mutator %q", name)
		m, _ := mutator.New(name)
		mutators = append(mutators, mutatorItem{Name: name, Mutator: m})
	}
	return mutators
}

// disablePatterns returns the --disable patterns followed by the
// disable_mutators patterns, in a new slice.
func disablePatterns(opts *models.Options) []string {
	return append(append([]string{}, opts.Mutator.DisableMutators...), opts.Config.DisableMutators...)
}

// warnIgnoredSelectors writes a warning for each enable or disable selector
// that matches no registered mutator and each ignore_source_lines pattern that
// does not compile, so typos are not silently ignored.
func warnIgnoredSelectors(w io.Writer, opts *models.Options) {
	selectors := append(disablePatterns(opts), opts.Config.EnableMutators...)
	var unknown *mutator.UnknownPatternsError
	if _, err := mutator.ParseSelector(selectors); errors.As(err, &unknown) {
		for _, selector := range unknown.Patterns {
			fmt.Fprintf(w, "warning: mutator selector %q matches no registered mutator\n", selector)
		}
	}
	for _, invalid := range filter.InvalidSourceLinePatterns(opts.Config.IgnoreSourceLines) {
		fmt.Fprintf(w, "warning: invalid ignore_source_lines regex %q ignored: %v\n", invalid.Pattern, invalid.Err)
	}
}

func loadGitDiffLines(opts *models.Options) (gitdiff.ChangedLines, error) {
	if !opts.GitDiff.Lines {
		return nil, nil
	}
	base := opts.GitDiff.Base
	if base == "" {
		base = detectDefaultBranch()
	}
	lines, err := gitdiff.ParseChangedLines(base)
	if err != nil {
		return nil, err
	}
	console.Verbose(opts, "Git diff filter active against %q (%d changed files)", base, len(lines))
	return lines, nil
}

func detectDefaultBranch() string {
	out, err := exec.Command("git", "symbolic-ref", "refs/remotes/origin/HEAD").Output()
	if err == nil {
		ref := strings.TrimSpace(string(out))
		return strings.TrimPrefix(ref, "refs/remotes/")
	}
	return "master"
}

// loadTargetPackages resolves the directory the run's go commands start in and
// loads the target packages from it.
func loadTargetPackages(runner runnerPolicy, files []string) (string, error) {
	goDir, err := resolveGoDir(runner, files)
	if err != nil {
		return "", err
	}
	astutil.ClearIdentifierCache()
	parser.ClearPackageCache()
	if err := parser.PreparePackages(files, goDir); err != nil {
		return "", fmt.Errorf("Cannot load target packages: %w", err)
	}
	return goDir, nil
}

// resolveGoDir returns the directory the run's go commands start in. A target
// outside any single module is an error only when mutago itself runs go test.
func resolveGoDir(runner runnerPolicy, files []string) (string, error) {
	goDir, err := goWorkDir(currentGoEnv(), files)
	if err == nil {
		return goDir, nil
	}
	if runner.goTest {
		return "", fmt.Errorf("Cannot resolve the module of the targets: %w", err)
	}
	return "", nil
}

// detectModulePath returns the output of `go list -m`. Outside a workspace
// that is the single module path; in a go.work workspace it holds one line
// per workspace module. ParseProfile accepts that newline-separated form
// and strips whichever module owns each coverage entry (#352).
func detectModulePath(goDir string) string {
	out, err := goCommandIn(context.Background(), goDir, "list", "-m").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func detectModuleRoot(goDir string) string {
	out, err := goCommandIn(context.Background(), goDir, "env", "GOMOD").Output()
	if err != nil {
		return ""
	}
	gomod := strings.TrimSpace(string(out))
	if gomod == "" || gomod == os.DevNull {
		return ""
	}
	return filepath.Dir(gomod)
}

func mutateAll(r *mutationRun, pkgs []importing.Package, coverageProfiles []*coverage.Profile) int {
	for i, importPkg := range pkgs {
		if r.ctx.Err() != nil {
			return returnError
		}
		var coverProfile *coverage.Profile
		if coverageProfiles != nil {
			coverProfile = coverageProfiles[i]
		}
		perTestProf, err := perTestForPackage(r, importPkg)
		if err != nil {
			return returnError
		}
		testPkg := r.exec.importPaths.forFiles(importPkg.Files)
		for _, file := range importPkg.Files {
			if r.ctx.Err() != nil {
				return returnError
			}
			if _, code := processFile(r, file, testPkg, coverProfile, perTestProf); code != 0 {
				return code
			}
		}
	}
	return 0
}

func configureAdaptiveTimeoutAndCoverage(opts *models.Options, pkgs []importing.Package, run *mutationRun) ([]*coverage.Profile, error) {
	if run.exec.runner.coverage {
		profiles, maxBaseline, err := prepareCoverageProfiles(run.ctx, opts, pkgs, run.exec, run.tmpDir, run.modulePath, run.report)
		if err != nil {
			return nil, err
		}
		if run.exec.runner.adaptive {
			applyAdaptiveTimeoutFromBaseline(opts, maxBaseline)
		}
		return profiles, nil
	}
	return nil, nil
}

func prepareCoverageProfiles(ctx context.Context, opts *models.Options, pkgs []importing.Package, ec execConfig, tmpDir string, modulePath string, report *models.Report) ([]*coverage.Profile, time.Duration, error) {
	profiles := make([]*coverage.Profile, len(pkgs))
	var maxBaseline time.Duration
	for i, importPkg := range pkgs {
		profile, elapsed, err := buildCoverageProfile(ctx, opts, ec.importPaths.forFiles(importPkg.Files), ec.goDir, tmpDir, modulePath, ec.extraTestFlags, ec.runner.adaptive)
		if err != nil {
			return nil, 0, err
		}
		profiles[i] = profile
		if profile != nil {
			report.HasCoverage = true
		}
		if elapsed > maxBaseline {
			maxBaseline = elapsed
		}
	}
	return profiles, maxBaseline, nil
}

func perTestForPackage(r *mutationRun, importPkg importing.Package) (*coverage.PerTestProfile, error) {
	if !r.exec.runner.perTest {
		return nil, nil
	}
	return buildPerTestCoverageProfile(r.ctx, r.stdout, r.opts, r.exec.importPaths.forFiles(importPkg.Files), r.modulePath, r.tmpDir, r.exec)
}

func processFile(r *mutationRun, file string, testPkg string, coverProfile *coverage.Profile, perTestProf *coverage.PerTestProfile) (int, int) {
	console.Verbose(r.opts, "Mutate %q", file)

	annotationProcessor := annotation.NewProcessor()
	defer annotationProcessor.Close()
	skipFilterProcessor := filter.NewSkipMakeArgsFilter()
	nonNegativeDecrementFilter := filter.NewNonNegativeDecrementFilter()
	sourceLineFilter := filter.NewSourceLineRegexFilter(r.opts.Config.IgnoreSourceLines)

	collectors := []filter.NodeCollector{annotationProcessor, skipFilterProcessor, nonNegativeDecrementFilter, sourceLineFilter}
	nodeFilters := []filter.NodeFilter{annotationProcessor, skipFilterProcessor, nonNegativeDecrementFilter, sourceLineFilter}

	checked, err := parser.ParseAndTypeCheckFile(file, collectors)
	if err != nil {
		return 0, returnError
	}
	src, fset, pkg, info := checked.File, checked.Fset, checked.Pkg, checked.Info
	originalSource, err := os.ReadFile(file)
	if err != nil {
		return 0, returnError
	}
	if r.exec.mode.materializes() {
		r.mu.Lock()
		if r.report.Sources == nil {
			r.report.Sources = make(map[string]string)
		}
		r.report.Sources[file] = string(originalSource)
		r.mu.Unlock()
	}

	if r.exec.mode.materializes() {
		if err := os.MkdirAll(r.tmpDir+"/"+filepath.Dir(file), 0755); err != nil {
			return 0, returnError
		}
		tmpFile := r.tmpDir + "/" + file
		originalFile := fmt.Sprintf("%s.original", tmpFile)
		if err := writeOriginalFile(file, originalFile, originalSource); err != nil {
			return 0, returnError
		}
		console.Debug(r.opts, "Save original into %q", originalFile)
	}

	tmpFile := r.tmpDir + "/" + file
	absFile, _ := filepath.Abs(file)

	fc := &fileContext{
		pkg:            pkg,
		testPkg:        testPkg,
		info:           info,
		fset:           fset,
		src:            src,
		sourceFile:     file,
		mutatedFile:    tmpFile,
		absFile:        absFile,
		coverProfile:   coverProfile,
		perTestProf:    perTestProf,
		filters:        nodeFilters,
		originalSource: originalSource,
		clauseHeads:    collectClauseHeads(src),
	}

	return mutateFile(r, fc)
}

func writeOriginalFile(source, dest string, data []byte) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	mode := info.Mode()
	if err := os.WriteFile(dest, data, mode); err != nil {
		return err
	}
	return os.Chmod(dest, mode)
}

func mutateFile(r *mutationRun, fc *fileContext) (int, int) {
	mutationID := 0

	if r.opts.Filter.Match == "" {
		mutationID = mutate(r, fc, fc.src, mutationID)
		return mutationID, 0
	}

	m, err := regexp.Compile(r.opts.Filter.Match)
	if err != nil {
		return 0, returnError
	}
	for _, f := range astutil.Functions(fc.src) {
		if m.MatchString(f.Name.Name) {
			mutationID = mutate(r, fc, f, mutationID)
		}
	}
	return mutationID, 0
}

func mutate(r *mutationRun, fc *fileContext, node ast.Node, mutationID int) int {
	for _, m := range r.mutators {
		mutationID = applyMutator(r, m, fc, node, mutationID)
	}
	r.sink.flush(fc)
	return mutationID
}

func applyMutator(r *mutationRun, m mutatorItem, fc *fileContext, node ast.Node, mutationID int) int {
	console.Debug(r.opts, "Mutator %s", m.Name)

	prepareMutantIdentities(r, fc, m)
	m.Mutator = annotation.DecoratorFilter(m.Mutator, m.Name, fc.filters...)
	visitEdits(r.ctx, fc.pkg, fc.info, node, fc.fset, fc.originalSource, m, func(mutation capturedMutation) {
		recordOneMutation(r, m, fc, mutation, mutationID)
		mutationID++
	})
	return mutationID
}

type preparedMutation struct {
	candidate scopeCandidate
	mutant    models.Mutant
	edit      mutationEdit
	relFile   string
}

func recordOneMutation(r *mutationRun, m mutatorItem, fc *fileContext, mutation capturedMutation, mutationID int) {
	prepared, ok := prepareScopedMutation(r, m, fc, mutation)
	if !ok {
		return
	}
	if reason := r.scope.Admit(prepared.candidate); reason != admitReason {
		noteRejectedMutation(r, prepared.candidate, reason)
		return
	}
	if r.opts.Exec.RunMutantID != "" && r.runMutantIDFound != nil {
		r.runMutantIDFound.Store(true)
	}
	r.sink.admit(fc, mutation.PositionedMutation, mutationID, prepared)
}

func prepareScopedMutation(r *mutationRun, m mutatorItem, fc *fileContext, mutation capturedMutation) (preparedMutation, bool) {
	physical := fc.fset.PositionFor(mutation.Position, false)
	adjusted := fc.fset.PositionFor(mutation.Position, true)
	mutant := models.Mutant{}
	mutant.Mutator.Location = &models.MutationLocation{
		Physical: models.Coordinate{Filename: fc.sourceFile, Line: int64(physical.Line)},
		Coverage: models.Coordinate{Filename: adjusted.Filename, Line: int64(adjusted.Line)},
	}
	mutant.Mutator.MutatorName = m.Name
	mutant.Mutator.OriginalFilePath = fc.sourceFile
	mutant.Mutator.OriginalStartLine = int64(adjusted.Line)

	if mutation.err != nil {
		recordCaptureFailure(r, mutant, mutation.err)
		return preparedMutation{}, false
	}
	relFile := r.roots.ModulePath(fc.absFile)
	edit := mutation.edit
	checksum := mutation.checksum(relFile, fc.originalSource)
	mutant.Checksum = checksum
	id, err := discoveredMutantID(r, fc, m, edit)
	if err != nil {
		recordCaptureFailure(r, mutant, err)
		return preparedMutation{}, false
	}
	mutant.ID = id
	return preparedMutation{
		candidate: scopeCandidate{
			repoFile: r.roots.RepoPath(fc.absFile),
			absFile:  fc.absFile,
			line:     int(mutant.Mutator.SourceLocation().Line),
			checksum: checksum,
			id:       id,
		},
		mutant:  mutant,
		edit:    edit,
		relFile: relFile,
	}, true
}

// Only execution results and --run-mutant-id use the stable ID.
func needsMutantIDs(r *mutationRun) bool {
	return r.exec.mode.executes() || r.opts.Exec.RunMutantID != ""
}

// prepareMutantIdentities assigns IDs to every edit of mutator m in the file.
// It must run before the filtered walk starts, because a walk changes the AST
// in place while each mutation is pending.
func prepareMutantIdentities(r *mutationRun, fc *fileContext, m mutatorItem) {
	if !needsMutantIDs(r) {
		return
	}
	if _, done := fc.identities[m.Name]; done {
		return
	}
	if fc.identities == nil {
		fc.identities = make(map[string]map[editKey]string)
	}
	relFile := r.roots.ModulePath(fc.absFile)
	fc.identities[m.Name] = mutantIdentities(fc.pkg, fc.info, fc.fset, fc.src, fc.originalSource, relFile, m.Name, m.Mutator)
}

// discoveredMutantID returns the stable ID that prepareMutantIdentities gave edit.
func discoveredMutantID(r *mutationRun, fc *fileContext, m mutatorItem, edit mutationEdit) (string, error) {
	if !needsMutantIDs(r) {
		return "", nil
	}
	if id, ok := fc.identities[m.Name][edit.key()]; ok {
		return id, nil
	}
	return "", fmt.Errorf("no stable ID for %s edit at bytes %d:%d", m.Name, edit.start, edit.end)
}

func recordCaptureFailure(r *mutationRun, mutant models.Mutant, err error) {
	if !r.exec.mode.materializes() {
		return
	}
	recordInternalError(r.results, mutant, err)
}

func noteRejectedMutation(r *mutationRun, c scopeCandidate, reason admissionDecision) {
	switch reason {
	case skipGitDiff:
		console.Debug(r.opts, "Skip %s:%d (not in git diff)", c.repoFile, c.line)
	case skipMutantID:
		console.Debug(r.opts, "Skip %s:%d (mutant id not selected)", c.repoFile, c.line)
	case skipDuplicate, skipBlacklist:
		if !r.exec.mode.materializes() {
			return
		}
		r.mu.Lock()
		r.report.Stats.DuplicatedCount++
		r.mu.Unlock()
	}
}

func buildJobCoverageScope(r *mutationRun, fc *fileContext, mutation mutago.PositionedMutation) jobCoverageScope {
	anchorPos := fc.clauseHeads.anchor(mutation.Position)
	var anchor coverageAnchor
	if anchorPos.IsValid() {
		anchorAdj := fc.fset.PositionFor(anchorPos, true)
		anchorRaw := fc.fset.PositionFor(anchorPos, false)
		anchor = coverageAnchor{
			file:             fc.absFile,
			relFile:          r.roots.ModulePath(filepath.Join(r.roots.module, anchorAdj.Filename)),
			rawLine:          anchorRaw.Line,
			line:             anchorAdj.Line,
			directiveShifted: anchorAdj.Filename != anchorRaw.Filename || anchorAdj.Line != anchorRaw.Line,
		}
	}
	return jobCoverageScope{
		profile:          fc.coverProfile,
		packageLevelDecl: isPackageLevelDecl(fc.src, mutation.Position),
		anchor:           anchor,
	}
}

func queueMutation(r *mutationRun, pool *executionPool, fc *fileContext, mutation mutago.PositionedMutation, mutationID int, originalSourceCode []byte, prepared preparedMutation) {
	job := execJob{
		ctx:            r.ctx,
		opts:           r.opts,
		pkg:            fc.pkg,
		test:           goTestTarget{pkg: fc.testPkg, dir: r.exec.goDir},
		mutant:         prepared.mutant,
		covScope:       buildJobCoverageScope(r, fc, mutation),
		runner:         r.exec.runner,
		perTestProf:    fc.perTestProf,
		extraTestFlags: r.exec.extraTestFlags,
		tmpDir:         r.tmpDir,
		out:            jobOutput{stdout: r.stdout, stderr: r.stderr},
		source: mutationSource{
			originalFile: fc.sourceFile,
			mutationFile: mutationFilePath(fc, mutationID),
			absFile:      fc.absFile,
			relFile:      prepared.relFile,
			moduleRoot:   r.roots.module,
			original:     originalSourceCode,
			edit:         prepared.edit,
		},
	}
	pool.submit(r.ctx, job)
}

// mutationFilePath is where mutant mutationID of fc's file is written.
func mutationFilePath(fc *fileContext, mutationID int) string {
	return fmt.Sprintf("%s.%d", fc.mutatedFile, mutationID)
}

func printDryRunReport(stdout io.Writer, total int, totals map[string]int) {
	if len(totals) > 0 {
		names := make([]string, 0, len(totals))
		for name := range totals {
			names = append(names, name)
		}
		sort.Strings(names)
		fmt.Fprintln(stdout, "\nPer-mutator totals across all files:")
		for _, name := range names {
			fmt.Fprintf(stdout, "  %-40s %d\n", name, totals[name])
		}
	}
	fmt.Fprintf(stdout, "\nTotal: %d mutation(s) would be generated. No files written, no tests run.\n", total)
	fmt.Fprintln(stdout, "Note: this count uses the same scope as a real run (changed lines, blacklist, duplicate edits, and --run-mutant-id). It does not apply coverage.")
}

// runBaselineChecks runs `go test` once per package without any mutations
// applied. A package whose baseline does not pass (including a build/compile
// failure) is meaningless to mutate: `go test` exits 1 and mapTestExitToResult
// classifies that as KILLED, so every mutant is "killed" by the pre-existing
// failure and the run reports a false 100% MSI (see #85). Fail fast with a tool
// error instead.
//
// The check runs by default for the built-in exec path. It is skipped for
// --coverage (the coverage build itself is the baseline and is validated
// separately), --no-exec, --dry-run, and custom --exec (the built-in `go test`
// baseline does not reflect a custom exec command). The --noop flag is now a
// no-op retained for backward compatibility, since the check is always on.
// When --timeout-coefficient is set, the check uses a generous timeout, measures
// the clean run, and sets the per-mutation timeout from that measurement.
func runBaselineChecks(ctx context.Context, stderr io.Writer, opts *models.Options, pkgs []importing.Package, ec execConfig) int {
	if !ec.runner.baseline {
		return 0 // returnOk
	}
	inv := goTestInvocation{
		kind:           baselineRun,
		dir:            ec.goDir,
		recursive:      opts.Test.Recursive,
		timeoutSeconds: opts.Exec.Timeout,
		testFlags:      ec.extraTestFlags,
	}
	measureAdaptive := ec.runner.adaptive
	if measureAdaptive {
		inv.timeoutSeconds = adaptiveBaselineTimeoutSeconds
		inv.testFlags = uncachedTestFlags(ec.extraTestFlags)
	}
	var maxBaseline time.Duration
	for _, importPkg := range pkgs {
		inv.target = ec.importPaths.forFiles(importPkg.Files)
		elapsed, code := runBaselineCheck(ctx, stderr, inv, importPkg.Files)
		if code != 0 {
			return code
		}
		if elapsed > maxBaseline {
			maxBaseline = elapsed
		}
	}
	if measureAdaptive {
		applyAdaptiveTimeoutFromBaseline(opts, maxBaseline)
	}
	console.Verbose(opts, "Baseline check passed — all packages green before mutation")
	return 0 // returnOk
}

// runBaselineCheck runs the baseline tests of one package, whose import path
// inv.target is empty when it could not be resolved, and returns how long
// they took.
func runBaselineCheck(ctx context.Context, stderr io.Writer, inv goTestInvocation, files []string) (time.Duration, int) {
	if ctx.Err() != nil {
		return 0, baselineCancelled(ctx, stderr)
	}
	if inv.target == "" {
		fmt.Fprintf(stderr, "Cannot resolve the package of %q — mutago must test the package of the mutated files\n", files)
		return 0, 3 // returnError
	}
	start := time.Now()
	out, err := inv.command(ctx).CombinedOutput()
	elapsed := time.Since(start)
	if ctx.Err() != nil {
		return 0, baselineCancelled(ctx, stderr)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Baseline test failed for %q — mutation testing requires a green baseline; fix the build/tests before running mutago:\n%s\n", inv.target, out)
		return 0, 3 // returnError
	}
	return elapsed, 0
}

// baselineCancelled reports that the run was cancelled during the baseline
// check.
func baselineCancelled(ctx context.Context, stderr io.Writer) int {
	fmt.Fprintf(stderr, "Baseline check cancelled: %v\n", ctx.Err())
	return 3 // returnError
}

func applyAdaptiveTimeoutFromBaseline(opts *models.Options, baseline time.Duration) {
	if opts.Exec.TimeoutCoefficient <= 0 || baseline <= 0 {
		return
	}
	derived := uint(math.Ceil(opts.Exec.TimeoutCoefficient * baseline.Seconds()))
	if derived < 1 {
		derived = 1
	}
	opts.Exec.Timeout = derived
	console.Verbose(opts, "Adaptive timeout: baseline %.2fs × %.1f = %ds",
		baseline.Seconds(), opts.Exec.TimeoutCoefficient, derived)
}

func buildCoverageProfile(ctx context.Context, opts *models.Options, pkgPath string, goDir string, tmpDir string, modulePath string, extraTestFlags []string, adaptive bool) (*coverage.Profile, time.Duration, error) {
	if !opts.Exec.Coverage {
		return nil, 0, nil
	}
	if pkgPath == "" {
		return nil, 0, fmt.Errorf("cannot determine package path for coverage")
	}
	profileDir := filepath.Join(tmpDir, "coverage", filepath.FromSlash(pkgPath))
	if err := os.MkdirAll(profileDir, 0755); err != nil {
		return nil, 0, fmt.Errorf("cannot create coverage directory for %q: %w", pkgPath, err)
	}
	profilePath := filepath.Join(profileDir, "coverage.out")
	coverageTestFlags := extraTestFlags
	timeout := opts.Exec.Timeout
	if adaptive {
		coverageTestFlags = uncachedTestFlags(extraTestFlags)
		timeout = adaptiveBaselineTimeoutSeconds
	}
	start := time.Now()
	inv := goTestInvocation{
		kind:           coverageRun,
		target:         pkgPath,
		dir:            goDir,
		recursive:      opts.Test.Recursive,
		timeoutSeconds: timeout,
		testFlags:      coverageTestFlags,
		profilePath:    profilePath,
	}
	if err := runCoverageProfile(ctx, inv); err != nil {
		return nil, time.Since(start), err
	}
	elapsed := time.Since(start)
	prof, err := coverage.ParseProfile(profilePath, modulePath)
	if err != nil {
		return nil, elapsed, fmt.Errorf("cannot parse coverage profile for %q: %w", pkgPath, err)
	}
	return prof, elapsed, nil
}

func validatePositiveTestCount(testFlags []string) error {
	for i := range testFlags {
		value, found := testCountValue(testFlags, i)
		if !found {
			continue
		}
		count, err := strconv.Atoi(value)
		if err != nil || count > 0 {
			continue
		}
		flag := testFlags[i]
		if !strings.Contains(flag, "=") {
			flag += " " + value
		}
		return fmt.Errorf("test count must be positive, got %d (%s)", count, flag)
	}
	return nil
}

func runCoverageProfile(ctx context.Context, inv goTestInvocation) error {
	cmd := inv.command(ctx)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("coverage test cancelled for %q: %w", inv.target, ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("coverage test failed for %q: %w\n%s", inv.target, err, out)
	}
	if _, err := os.Stat(inv.profilePath); err != nil {
		return fmt.Errorf("coverage profile not created for %q", inv.target)
	}
	return nil
}

// buildPerTestCoverageProfile maps each line of pkgPath to the tests that cover
// it. With --test-recursive the tests of every subpackage are profiled too, so
// the -run filter keeps them eligible just as the recursive mutant run does.
// A profile it cannot build is nil, so mutants run against the full suite.
// A cancelled run is an error instead, so no mutant runs at all.
func buildPerTestCoverageProfile(ctx context.Context, stdout io.Writer, opts *models.Options, pkgPath string, modulePath string, tmpDir string, ec execConfig) (*coverage.PerTestProfile, error) {
	if pkgPath == "" {
		return nil, nil
	}
	tc := perTestToolchain{ctx: ctx, testFlags: ec.extraTestFlags, timeoutSeconds: opts.Exec.Timeout, dir: ec.goDir}
	pkgs, err := coverage.ListTestPackages(tc, pkgPath, opts.Test.Recursive)
	if err != nil {
		return perTestUnavailable(ctx, opts, pkgPath, err)
	}
	testCount := 0
	for _, pkg := range pkgs {
		testCount += len(pkg.Tests)
	}
	if testCount > 0 {
		fmt.Fprintf(stdout, "Building per-test coverage map for %q (%d tests)...\n", pkgPath, testCount)
	}
	prof, err := coverage.BuildPerTestProfileForPackages(tc, pkgPath, pkgs, modulePath, tmpDir, ec.numWorkers)
	if err != nil {
		return perTestUnavailable(ctx, opts, pkgPath, err)
	}
	if prof != nil {
		console.Verbose(opts, "Per-test coverage map built for %q", pkgPath)
	}
	return prof, nil
}

// perTestUnavailable returns the run's cancellation, or no profile when the
// run goes on.
func perTestUnavailable(ctx context.Context, opts *models.Options, pkgPath string, err error) (*coverage.PerTestProfile, error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	console.Verbose(opts, "Per-test coverage unavailable for %q: %v", pkgPath, err)
	return nil, nil
}

type executionPool struct {
	jobs         chan execJob
	workers      sync.WaitGroup
	stopProgress chan struct{}
	progress     sync.WaitGroup
}

func startExecutionPool(numWorkers int, results *completedResults, tmpDir string) *executionPool {
	stableExec := prepareStableExec(tmpDir)
	pool := &executionPool{jobs: make(chan execJob, numWorkers*2), stopProgress: make(chan struct{})}
	for i := 0; i < numWorkers; i++ {
		pool.workers.Add(1)
		go func(paths stableExecPaths) {
			defer pool.workers.Done()
			for job := range pool.jobs {
				if job.ctx != nil && job.ctx.Err() != nil {
					continue
				}
				runExecJob(withStableExec(job, paths), results)
			}
		}(stableExecPaths{wrapper: stableExec, bin: stableBinForWorker(tmpDir, stableExec, i)})
	}
	pool.progress.Add(1)
	go func() {
		defer pool.progress.Done()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				results.reportProgress()
			case <-pool.stopProgress:
				return
			}
		}
	}()
	return pool
}

func (pool *executionPool) submit(ctx context.Context, job execJob) {
	select {
	case <-ctx.Done():
	case pool.jobs <- job:
	}
}

func stableBinForWorker(tmpDir, wrapper string, id int) string {
	if wrapper == "" {
		return ""
	}
	return filepath.Join(tmpDir, fmt.Sprintf("stable-bin-%d", id))
}

func withStableExec(job execJob, paths stableExecPaths) execJob {
	if paths.wrapper == "" {
		return job
	}
	ctx := job.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	job.ctx = context.WithValue(ctx, stableExecKey{}, paths)
	return job
}

// stableExecKey carries the Darwin test-binary reuse paths for one worker.
// macOS re-checks each new executable path. Reusing one file avoids that wait.
type stableExecKey struct{}

type stableExecPaths struct {
	wrapper string
	bin     string
}

func stableExecFrom(ctx context.Context) stableExecPaths {
	if ctx == nil {
		return stableExecPaths{}
	}
	paths, _ := ctx.Value(stableExecKey{}).(stableExecPaths)
	return paths
}

// prepareStableExec installs the Darwin inode-reuse wrapper. Other platforms
// pay little to execute a new test binary, and the extra copy would be pure cost.
func prepareStableExec(tmpDir string) string {
	if runtime.GOOS != "darwin" || tmpDir == "" {
		return ""
	}
	path, err := writeStableExecWrapper(tmpDir)
	if err != nil {
		return ""
	}
	return path
}

// stableExecScript copies the just-linked test binary onto a reused file in
// MUTAGO_STABLE_DIR, then execs that file. The file name is the binary's base
// name, so a recursive `go test` can run rec.test and sub.test at the same time
// without one overwriting the other. The first run creates the file. Later runs
// of the same name truncate it in place. A copy failure falls back to the
// original path so the mutant is still executed.
const stableExecScript = `#!/bin/sh
src="$1"
shift
dir="${MUTAGO_STABLE_DIR-}"
unset MUTAGO_STABLE_DIR
if [ -n "$dir" ] && mkdir -p "$dir"; then
	stable="$dir/$(basename "$src")"
	if cat "$src" > "$stable" && chmod +x "$stable"; then
		exec "$stable" "$@"
	fi
fi
exec "$src" "$@"
`

func writeStableExecWrapper(dir string) (string, error) {
	path := filepath.Join(dir, "mutago-stable-exec.sh")
	if err := os.WriteFile(path, []byte(stableExecScript), 0755); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0755); err != nil {
		return "", err
	}
	return path, nil
}

func (pool *executionPool) stop() {
	close(pool.jobs)
	pool.workers.Wait()
	close(pool.stopProgress)
	pool.progress.Wait()
}

func removeTmpDir(stderr io.Writer, opts *models.Options, tmpDir string) {
	if opts.General.DoNotRemoveTmpFolder {
		return
	}
	if err := os.RemoveAll(tmpDir); err != nil {
		fmt.Fprintf(stderr, "mutago: cannot remove %s: %v\n", tmpDir, err)
		return
	}
	console.Debug(opts, "Remove %q", tmpDir)
}

type finalizationPlan uint8

const (
	finalizeMissingMutant finalizationPlan = iota
	finalizeBaseline
	finalizeReportsThenError
	finalizeReportsThenIndividual
	finalizeReportsThenGates
)

func planFinalization(opts *models.Options, report *models.Report, found bool) finalizationPlan {
	if opts.Exec.RunMutantID != "" && !found {
		return finalizeMissingMutant
	}
	if opts.Baseline.Update && report.Stats.ErrorCount == 0 {
		return finalizeBaseline
	}
	if report.Stats.ErrorCount > 0 {
		return finalizeReportsThenError
	}
	if opts.Exec.RunMutantID != "" {
		return finalizeReportsThenIndividual
	}
	return finalizeReportsThenGates
}

func finalizeResults(stdout, stderr io.Writer, opts *models.Options, report *models.Report, bl baseline.Snapshot, roots sourceRoots, runMutantIDFound bool) int {
	plan := planFinalization(opts, report, runMutantIDFound)
	switch plan {
	case finalizeMissingMutant:
		return checkRunMutantIDFound(stderr, opts, runMutantIDFound)
	case finalizeBaseline:
		_, code := handleBaselineUpdate(stdout, stderr, opts, report, roots.module)
		return code
	}

	printResultsIfNeeded(stdout, opts, report, roots)

	if code := writeAllReports(stderr, opts, report, roots); code != returnOk {
		return code
	}

	switch plan {
	case finalizeReportsThenError:
		fmt.Fprintf(stderr, "mutago: %d mutant(s) could not be tested\n", report.Stats.ErrorCount)
		return returnError
	case finalizeReportsThenIndividual:
		return returnOk
	default:
		return checkQualityGates(stderr, opts, report, bl)
	}
}

func checkRunMutantIDFound(stderr io.Writer, opts *models.Options, found bool) int {
	if opts.Exec.RunMutantID != "" && !found {
		fmt.Fprintf(stderr, "No mutant with ID %q was found\n", opts.Exec.RunMutantID)
		return returnError
	}
	return returnOk
}

func handleBaselineUpdate(stdout, stderr io.Writer, opts *models.Options, report *models.Report, moduleRoot string) (bool, int) {
	if !opts.Baseline.Update {
		return false, 0
	}
	if err := baseline.Write(opts.Baseline.File, report.Escaped, moduleRoot); err != nil {
		_, _ = fmt.Fprintf(stderr, "Cannot write baseline: %v\n", err)
		return true, returnError
	}
	fmt.Fprintf(stdout, "Baseline written to %q (%d surviving mutant(s))\n", opts.Baseline.File, len(report.Escaped))
	return true, returnOk
}

func printResultsIfNeeded(stdout io.Writer, opts *models.Options, report *models.Report, roots sourceRoots) {
	if opts.Exec.RunMutantID == "" {
		printSummary(stdout, report)
	}
	if opts.Logger.GitHub {
		printGitHubAnnotations(stdout, report, roots)
	}
}

func writeAllReports(stderr io.Writer, opts *models.Options, report *models.Report, roots sourceRoots) int {
	specs := []reportSpec{
		{
			enabled:  opts.Config.JSONOutput,
			write:    func() error { return reportmaker.MakeJSONReport(*report) },
			savedMsg: "Save report into %q", fileName: models.ReportFileName,
		},
		{
			enabled:  opts.Logger.SummaryJSON,
			write:    func() error { return reportmaker.MakeSummaryJSONReport(report.Stats) },
			savedMsg: "Save summary into %q", fileName: models.ReportSummaryJSONFileName,
		},
		{
			enabled:  opts.Logger.AgenticJSON,
			write:    func() error { return reportmaker.MakeAgenticJSONReport(*report, roots.module) },
			savedMsg: "Save agentic report into %q", fileName: models.ReportAgenticJSONFileName,
		},
		{
			enabled:  opts.Logger.GitLab,
			write:    func() error { return reportmaker.MakeGitLabReport(*report, roots.RepoPath) },
			savedMsg: "Save GitLab report into %q", fileName: models.ReportGitLabJSONFileName,
		},
		{
			enabled:  opts.Config.HTMLOutput || opts.General.HTMLOutput,
			write:    func() error { return reportmaker.MakeHTMLReport(*report) },
			savedMsg: "Save report into %q", fileName: models.ReportHTMLFileName,
		},
	}
	for _, s := range specs {
		if code := writeReport(stderr, opts, s); code != returnOk {
			return code
		}
	}
	return returnOk
}

type reportSpec struct {
	enabled  bool
	write    func() error
	savedMsg string
	fileName string
}

func writeReport(stderr io.Writer, opts *models.Options, s reportSpec) int {
	if !s.enabled {
		return returnOk
	}
	if err := s.write(); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s\n", err.Error())
		return returnError
	}
	console.Verbose(opts, s.savedMsg, s.fileName)
	return returnOk
}

func printSummary(stdout io.Writer, report *models.Report) {
	msiPct := report.Stats.Msi * 100
	covMsiPct := report.Stats.CoveredCodeMsi * 100
	fmt.Fprintf(stdout,
		"The mutation score is %.2f%% (%d killed, %d escaped, %d errored, %d not covered, %d skipped, %d total)\n",
		msiPct,
		report.Stats.KilledCount,
		report.Stats.EscapedCount,
		report.Stats.ErrorCount,
		report.Stats.NotCoveredCount,
		report.Stats.SkippedCount,
		report.Stats.TotalMutantsCount,
	)
	if report.HasCoverage {
		fmt.Fprintf(stdout, "The covered-code mutation score is %.2f%%\n", covMsiPct)
	}

	if len(report.MutatorStats) > 0 {
		fmt.Fprintln(stdout, "\nPer-mutator breakdown:")
		sorted := make([]models.MutatorStats, len(report.MutatorStats))
		copy(sorted, report.MutatorStats)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
		for _, ms := range sorted {
			killRate := 0.0
			if ms.Total > 0 {
				killRate = float64(ms.Killed) / float64(ms.Total) * 100
			}
			fmt.Fprintf(stdout, "  %-35s  killed %3d / %-3d  (%.0f%%)\n", ms.Name, ms.Killed, ms.Total, killRate)
		}
	}
}

func printGitHubAnnotations(stdout io.Writer, report *models.Report, roots sourceRoots) {
	for _, m := range report.Escaped {
		// GitHub resolves annotation paths against the repository root.
		location := m.Mutator.SourceLocation()
		filePath := roots.RepoPath(location.Filename)
		fmt.Fprintf(stdout, "::warning file=%s,line=%d,title=Mutant escaped (%s)::Escaped mutation at %s:%d — add a test to kill it\n",
			filePath,
			location.Line,
			m.Mutator.MutatorName,
			filePath,
			location.Line,
		)
	}
}

func checkQualityGates(stderr io.Writer, opts *models.Options, report *models.Report, bl baseline.Snapshot) int {
	if opts.Score.IgnoreMsiWithNoMutations && report.Stats.TotalMutantsCount == 0 {
		return returnOk
	}

	minMsi := resolveThreshold(opts.Score.MinMsi, opts.Config.MinMsi)
	minCoveredMsi := resolveThreshold(opts.Score.MinCoveredMsi, opts.Config.MinCoveredMsi)

	escapedFail := checkEscapedGate(stderr, opts, report, bl)
	msiFail := checkMsiGate(stderr, report, minMsi)
	coveredFail := checkCoveredMsiGate(stderr, report, minCoveredMsi)

	if escapedFail || msiFail || coveredFail {
		return returnMsiThresholdNotMet
	}
	return returnOk
}

func resolveThreshold(cliValue, configValue float64) float64 {
	if cliValue < 0 {
		return configValue
	}
	return cliValue
}

func checkEscapedGate(stderr io.Writer, opts *models.Options, report *models.Report, bl baseline.Snapshot) bool {
	if !opts.Score.FailOnEscaped {
		return false
	}
	escapes := bl.Compare(report.Escaped)
	if len(escapes.Mutants) == 0 {
		return false
	}
	qualifier := ""
	if escapes.BaselinePresent {
		qualifier = "new "
	}
	fmt.Fprintf(stderr, "%d %smutant(s) escaped. Add tests that fail on them.\n", len(escapes.Mutants), qualifier)
	return true
}

const msiEpsilon = 1e-9

func checkMsiGate(stderr io.Writer, report *models.Report, minMsi float64) bool {
	msiPct := report.Stats.Msi * 100
	if minMsi >= 0 && (minMsi-msiPct) > msiEpsilon {
		fmt.Fprintf(stderr, "MSI %.2f%% is below minimum required %.2f%%\n", msiPct, minMsi)
		return true
	}
	return false
}

func checkCoveredMsiGate(stderr io.Writer, report *models.Report, minCoveredMsi float64) bool {
	if minCoveredMsi <= 0 {
		return false
	}
	if !report.HasCoverage {
		fmt.Fprintf(stderr, "Covered MSI cannot be checked: --coverage was not enabled (score is always 0 without a profile)\n")
		return true
	}
	covMsiPct := report.Stats.CoveredCodeMsi * 100
	if (minCoveredMsi - covMsiPct) > msiEpsilon {
		fmt.Fprintf(stderr, "Covered MSI %.2f%% is below minimum required %.2f%%\n", covMsiPct, minCoveredMsi)
		return true
	}
	return false
}

type mutationEdit struct {
	start       int
	end         int
	replacement []byte
	layout      *blockLayout
	span        byteRange // Bytes replaced within layout's print.
	slot        int       // One-based statement index, or zero for a whole-node edit.
}

func (e mutationEdit) surroundingText() (before, after []byte) {
	if e.layout == nil {
		return nil, nil
	}
	base := e.layout.base.replacement
	return base[:e.span.start], base[e.span.end:]
}

func captureMutationEdit(fset *token.FileSet, node ast.Node, startPos, endPos token.Pos, original []byte) (mutationEdit, error) {
	start := fset.PositionFor(startPos, false).Offset
	end := fset.PositionFor(endPos, false).Offset
	if start < 0 || end < start || end > len(original) {
		return mutationEdit{}, fmt.Errorf("invalid mutation range %d:%d for %d-byte source", start, end, len(original))
	}
	var printed bytes.Buffer
	if err := printer.Fprint(&printed, fset, node); err != nil {
		return mutationEdit{}, err
	}
	return mutationEdit{start: start, end: end, replacement: reindentReplacement(original, start, printed.Bytes())}, nil
}

// reindentReplacement shifts the lines after the first line of printed by the
// indentation of the line that holds start in original. The printer renders a
// node at a base indentation of zero, so without this shift every later line
// of a multi-line replacement loses the indentation of its original line and
// a closing brace appears to move out of its block (#354). The first line
// needs no shift: the source before start already supplies its indentation.
// A line that starts inside a raw string or a block comment keeps its text,
// because that text is literal content rather than code indentation.
func reindentReplacement(original []byte, start int, printed []byte) []byte {
	first := bytes.IndexByte(printed, '\n')
	if first < 0 {
		return printed
	}
	indent := lineIndent(original, start)
	if len(indent) == 0 {
		return printed
	}
	verbatim := verbatimRanges(printed)
	offset := first + 1
	out := make([]byte, offset, len(printed))
	copy(out, printed[:offset])
	for line := range bytes.Lines(printed[offset:]) {
		for len(verbatim) > 0 && verbatim[0].end <= offset {
			verbatim = verbatim[1:]
		}
		if line[0] != '\n' && (len(verbatim) == 0 || offset <= verbatim[0].start) {
			out = append(out, indent...)
		}
		out = append(out, line...)
		offset += len(line)
	}
	return out
}

// lineIndent returns the leading tabs and spaces of the line that holds
// offset start in original.
func lineIndent(original []byte, start int) []byte {
	lineStart := bytes.LastIndexByte(original[:start], '\n') + 1
	indentEnd := lineStart
	for indentEnd < start && (original[indentEnd] == ' ' || original[indentEnd] == '\t') {
		indentEnd++
	}
	return original[lineStart:indentEnd]
}

type byteRange struct {
	start int
	end   int
}

// verbatimRanges returns the byte ranges of raw string literals and block
// comments in printed. The text inside those tokens is content, not code, so
// reindentation must not touch a line that starts inside one of them.
func verbatimRanges(printed []byte) []byteRange {
	if bytes.IndexByte(printed, '`') < 0 && !bytes.Contains(printed, []byte("/*")) {
		return nil
	}
	fset := token.NewFileSet()
	file := fset.AddFile("replacement.go", -1, len(printed))
	var scan scanner.Scanner
	scan.Init(file, printed, nil, scanner.ScanComments)
	var ranges []byteRange
	for {
		pos, tok, lit := scan.Scan()
		if tok == token.EOF {
			return ranges
		}
		if !isVerbatim(tok, lit) {
			continue
		}
		start := file.Offset(pos)
		ranges = append(ranges, byteRange{start: start, end: start + len(lit)})
	}
}

func isVerbatim(tok token.Token, lit string) bool {
	if tok == token.STRING {
		return strings.HasPrefix(lit, "`")
	}
	return tok == token.COMMENT && strings.HasPrefix(lit, "/*")
}

func (e mutationEdit) materialize(original []byte) ([]byte, error) {
	if e.start < 0 || e.end < e.start || e.end > len(original) {
		return nil, fmt.Errorf("invalid mutation range %d:%d for %d-byte source", e.start, e.end, len(original))
	}
	return e.splice(original[:e.start], original[e.end:]), nil
}

func (e mutationEdit) splice(left, right []byte) []byte {
	before, after := e.surroundingText()
	out := make([]byte, 0, len(left)+len(before)+len(e.replacement)+len(after)+len(right))
	out = append(out, left...)
	out = append(out, before...)
	out = append(out, e.replacement...)
	out = append(out, after...)
	return append(out, right...)
}

// checksum hashes the file identity, the edit's byte offsets, the
// original text and the replacement, so two mutants are deduplicated only when
// they produce byte-identical edits at the same location in the same file
// (#103). Keys are 32-char MD5 hex strings to stay compatible with the
// --blacklist file format.
func (m capturedMutation) checksum(file string, original []byte) string {
	edit := m.edit
	before, after := edit.surroundingText()
	p := m.checksumPrefix
	var h hash.Hash
	if edit.layout == nil || p == nil {
		h = checksumStart(file, original, edit)
		h.Write(before)
	} else {
		if p.state == nil || p.offset > len(before) {
			*p = prefixHash{state: checksumStart(file, original, edit)}
		}
		h = p.branch(before)
	}
	h.Write(edit.replacement)
	h.Write(after)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func checksumStart(file string, original []byte, edit mutationEdit) hash.Cloner {
	h := md5.New().(hash.Cloner)
	fmt.Fprintf(h, "%s\x00%d\x00", file, edit.start)
	h.Write(original[edit.start:edit.end])
	h.Write([]byte{0})
	return h
}

func shiftedLineCovered(profile *coverage.Profile, shifted bool, relFile string, line int) bool {
	if !shifted || relFile == "" {
		return false
	}
	if profile.IsCoveredRelative(relFile, line) {
		return true
	}
	return profile.IsLineCoveredAnywhere(line)
}

func anchorCovered(profile *coverage.Profile, a coverageAnchor) bool {
	if a.rawLine > 0 && profile.IsCovered(a.file, a.rawLine) {
		return true
	}
	if a.directiveShifted {
		return shiftedLineCovered(profile, true, a.relFile, a.line)
	}
	return false
}

// mutationCovered uses coverage coordinates. For shifted positions, retain the
// relative-path and line-only fallbacks for blocks that span a directive (#84).
func mutationCovered(job execJob) bool {
	cov := job.covScope
	location := job.mutant.Mutator.CoverageLocation()
	if cov.profile.IsCovered(location.Filename, int(location.Line)) {
		return true
	}
	if anchorCovered(cov.profile, cov.anchor) {
		return true
	}
	physical := job.mutant.Mutator.SourceLocation()
	shifted := location.Filename != job.source.absFile || location.Line != physical.Line
	relFile := baseline.RelPath(filepath.Join(job.source.moduleRoot, location.Filename), job.source.moduleRoot)
	return shiftedLineCovered(cov.profile, shifted, relFile, int(location.Line))
}

// isPackageLevelDecl reports whether pos lies within a package-level
// GenDecl (const, var, type, import) in file. Declarations at package scope are
// not executable statements, so `go test` coverage profiles never record them as
// covered. The --coverage filter must therefore not skip mutations at such
// positions, even when the profile has no entry for the line (see #83).
func isPackageLevelDecl(file ast.Node, pos token.Pos) bool {
	f, ok := file.(*ast.File)
	if !ok {
		return false
	}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		if pos >= gen.Pos() && pos <= gen.End() {
			return true
		}
	}
	return false
}

// runExecJob tests one mutant and records its outcome in results.
func runExecJob(job execJob, results *completedResults) {
	opts := job.opts
	mutant := job.mutant

	startLine := mutant.Mutator.CoverageLocation().Line
	notCovered := !job.covScope.packageLevelDecl && job.covScope.profile != nil && startLine > 0 && !mutationCovered(job)
	if notCovered {
		recordNotCovered(results, mutant, mutantLocation(opts, mutant))
		return
	}

	mutatedSourceCode, err := job.source.edit.materialize(job.source.original)
	if err == nil {
		err = os.WriteFile(job.source.mutationFile, mutatedSourceCode, 0666)
	}
	if err != nil {
		recordInternalError(results, mutant, err)
		return
	}

	outcome, execExitCode := executeRunner(job, &mutant)
	console.Debug(opts, "Exited with %d", execExitCode)

	recordMutantResult(results, mutant, outcome, mutantLocation(opts, mutant))
}

func mutantLocation(opts *models.Options, mutant models.Mutant) string {
	// Console locations are for the user at the terminal, so they stay
	// relative to the working directory rather than using the module-root
	// identity path from baseline.RelPath.
	location := mutant.Mutator.SourceLocation()
	loc := location.Filename
	if rel, err := filepath.Rel(".", loc); err == nil {
		loc = filepath.ToSlash(rel)
	}
	if location.Line > 0 {
		loc = fmt.Sprintf("%s:%d", loc, location.Line)
	}
	if (opts.General.Debug || opts.General.Verbose) && mutant.Checksum != "" {
		return fmt.Sprintf("%s (%s) [checksum: %s]", loc, mutant.Mutator.MutatorName, mutant.Checksum)
	}
	return fmt.Sprintf("%s (%s)", loc, mutant.Mutator.MutatorName)
}

func runBuiltinExec(job execJob, mutant *models.Mutant) int {
	opts := job.opts
	console.Debug(opts, "Execute built-in exec command for mutation")

	diff, code := computeDiff(job.ctx, job.out.stderr, job.source.originalFile, job.source.mutationFile, mutant)
	if code != 0 {
		return code
	}

	overlayName, code := prepareOverlay(job.out.stderr, job.tmpDir, job.source.originalFile, job.source.mutationFile)
	if code != 0 {
		return code
	}
	defer os.Remove(overlayName)

	execExitCode := runGoTest(job, overlayName)

	mutant.Diff = string(diff)
	return mapTestExitToResult(execExitCode)
}

func computeDiff(ctx context.Context, stderr io.Writer, file, mutationFile string, mutant *models.Mutant) ([]byte, int) {
	if ctx == nil {
		ctx = context.Background()
	}
	diff, err := exec.CommandContext(ctx, "diff", "--label=Original", "--label=New", "-u", file, mutationFile).CombinedOutput()
	if mutant.Mutator.OriginalStartLine <= 0 {
		mutant.Mutator.OriginalStartLine = parser.FindOriginalStartLine(diff)
	}

	diffExitCode, ok := commandExitCode(err)
	if !ok {
		fmt.Fprintf(stderr, "mutago: diff error: %v\n", err)
		return nil, 3
	}
	if diffExitCode != 0 && diffExitCode != 1 {
		fmt.Fprintf(stderr, "mutago: diff exited with code %d\n", diffExitCode)
		return nil, 3
	}
	return diff, 0
}

func prepareOverlay(stderr io.Writer, tmpDir, file, mutationFile string) (string, int) {
	absOrig, _ := filepath.Abs(file)
	absMut, _ := filepath.Abs(mutationFile)
	overlayName, err := writeOverlayFile(tmpDir, absOrig, absMut)
	if err != nil {
		fmt.Fprintf(stderr, "mutago: cannot create overlay file: %v\n", err)
		return "", 3
	}
	return overlayName, 0
}

func runGoTest(job execJob, overlayName string) int {
	location := job.mutant.Mutator.CoverageLocation()
	ctx, opts := job.ctx, job.opts
	if job.test.pkg == "" {
		fmt.Fprintf(job.out.stderr, "mutago: cannot resolve the package of %q to test\n", job.source.originalFile)
		return 3
	}
	inv := goTestInvocation{
		kind:           mutantRun,
		target:         job.test.pkg,
		dir:            job.test.dir,
		recursive:      opts.Test.Recursive,
		timeoutSeconds: opts.Exec.Timeout,
		testFlags:      job.extraTestFlags,
		overlay:        overlayName,
		runFilter:      perTestRunFilter(job.perTestProf, location.Filename, int(location.Line)),
	}

	if ctx == nil {
		ctx = context.Background()
	}
	stable := stableExecFrom(ctx)
	inv.execProgram = stable.wrapper
	goTestCmd := inv.command(ctx)
	if stable.wrapper != "" && stable.bin != "" && !hasTestFlag(job.extraTestFlags, "exec") {
		goTestCmd.Env = append(goTestCmd.Env, "MUTAGO_STABLE_DIR="+stable.bin)
	}
	test, err := goTestCmd.CombinedOutput()

	execExitCode, ok := commandExitCode(err)
	if !ok {
		fmt.Fprintf(job.out.stderr, "mutago: go test error: %v\n", err)
		return 3
	}

	if opts.General.Debug {
		fmt.Fprintf(job.out.stdout, "%s\n", test)
	}
	return classifyGoTestResult(execExitCode, test)
}

func classifyGoTestResult(execExitCode int, output []byte) int {
	if execExitCode != 1 {
		return execExitCode
	}
	if bytes.Contains(output, []byte("[build failed]")) || bytes.Contains(output, []byte("[setup failed]")) {
		return 2
	}
	// A failing test can print the signal text in its own diagnostic.
	if bytes.Contains(output, []byte("signal: killed")) && !bytes.Contains(output, []byte("--- FAIL: ")) {
		return 3
	}
	return execExitCode
}

func runCustomExec(job execJob, mutant *models.Mutant) int {
	ctx, opts := job.ctx, job.opts
	file, mutationFile := job.source.originalFile, job.source.mutationFile
	console.Debug(opts, "Execute %q for mutation", opts.Exec.Exec)

	extDiff, _ := exec.Command("diff", "--label=Original", "--label=New", "-u", file, mutationFile).CombinedOutput()
	if mutant.Mutator.OriginalStartLine <= 0 {
		mutant.Mutator.OriginalStartLine = parser.FindOriginalStartLine(extDiff)
	}
	mutant.Diff = string(extDiff)

	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Exec.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(opts.Exec.Timeout)*time.Second)
		defer cancel()
	}
	execCommand := exec.CommandContext(ctx, job.runner.command[0], job.runner.command[1:]...)
	execCommand.Env = append(os.Environ(), []string{
		"MUTATE_CHANGED=" + mutationFile,
		fmt.Sprintf("MUTATE_DEBUG=%t", opts.General.Debug),
		"MUTATE_ORIGINAL=" + file,
		"MUTATE_PACKAGE=" + job.pkg.Path(),
		fmt.Sprintf("MUTATE_TIMEOUT=%d", opts.Exec.Timeout),
		fmt.Sprintf("MUTATE_VERBOSE=%t", opts.General.Verbose),
		fmt.Sprintf("MUTATE_NO_DIFFS=%t", opts.General.NoDiffs),
	}...)
	if opts.Test.Recursive {
		execCommand.Env = append(execCommand.Env, "TEST_RECURSIVE=true")
	}

	wait, err := startRunner(ctx, execCommand, job.out.stdout, job.out.stderr)
	if err != nil {
		fmt.Fprintf(job.out.stderr, "mutago: custom exec failed to start: %v\n", err)
		return 3
	}

	err = wait()
	if ctx.Err() != nil {
		fmt.Fprintf(job.out.stderr, "mutago: custom exec timed out or was cancelled: %v\n", ctx.Err())
		return 3
	}
	execExitCode, ok := commandExitCode(err)
	if !ok {
		fmt.Fprintf(job.out.stderr, "mutago: custom exec wait error: %v\n", err)
		return 3
	}
	return execExitCode
}

func commandExitCode(err error) (code int, ok bool) {
	if err == nil {
		return 0, true
	}
	if e, isExit := err.(*exec.ExitError); isExit {
		return e.Sys().(syscall.WaitStatus).ExitStatus(), true
	}
	return 0, false
}

func writeOverlayFile(tmpDir, absOrig, absMut string) (string, error) {
	overlayData, err := json.Marshal(struct {
		Replace map[string]string `json:"Replace"`
	}{Replace: map[string]string{absOrig: absMut}})
	if err != nil {
		return "", err
	}

	f, err := os.CreateTemp(tmpDir, "mutago-overlay-*.json")
	if err != nil {
		return "", err
	}
	if _, err := f.Write(overlayData); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), f.Close()
}

func perTestRunFilter(perTestProf *coverage.PerTestProfile, absFile string, startLine int) string {
	if perTestProf == nil || startLine <= 0 {
		return ""
	}
	tests := perTestProf.CoveringTests(absFile, startLine)
	if len(tests) == 0 {
		return ""
	}
	return "^(" + strings.Join(tests, "|") + ")$"
}

func mapTestExitToResult(execExitCode int) int {
	switch execExitCode {
	case 0:
		return 1
	case 1:
		return 0
	}
	return execExitCode
}

func recordMutantResult(results *completedResults, mutant models.Mutant, outcome models.MutantOutcome, msg string) {
	switch outcome {
	case models.OutcomeKilled:
		mutant.ProcessOutput = fmt.Sprintf("%s %s\n", console.KILLED, msg)
	case models.OutcomeEscaped:
		mutant.ProcessOutput = fmt.Sprintf("%s %s\n", console.ESCAPED, msg)
	case models.OutcomeSkipped:
		mutant.ProcessOutput = fmt.Sprintf("%s %s\n", console.SKIP, msg)
	default:
		mutant.ProcessOutput = fmt.Sprintf("%s exit code for %s\n", console.UNKNOWN, msg)
		outcome = models.OutcomeErrored
	}
	results.record(outcome, mutant)
}

func recordNotCovered(results *completedResults, mutant models.Mutant, msg string) {
	mutant.ProcessOutput = fmt.Sprintf("NOT COVERED %s\n", msg)
	results.record(models.OutcomeNotCovered, mutant)
}

func recordInternalError(results *completedResults, mutant models.Mutant, err error) {
	mutant.ProcessOutput = fmt.Sprintf("INTERNAL ERROR %s\n", err.Error())
	results.record(models.OutcomeErrored, mutant)
}

func loadBlacklist(files []string) (map[string]struct{}, error) {
	bl := map[string]struct{}{}
	for _, f := range files {
		c, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("cannot read blacklist file %q: %w", f, err)
		}
		for _, line := range strings.Split(string(c), "\n") {
			if line == "" {
				continue
			}
			if len(line) != 32 {
				return nil, fmt.Errorf("%q is not a MD5 checksum", line)
			}
			bl[line] = struct{}{}
		}
	}
	return bl, nil
}
