package engine

import (
	"bytes"
	"go/ast"
	"go/types"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/quality-gates/mutago/v2"
	"github.com/quality-gates/mutago/v2/internal/baseline"
	"github.com/quality-gates/mutago/v2/internal/models"
	"github.com/quality-gates/mutago/v2/mutator"
)

func TestGenerateDiscoversStableIDsOnlyWhenSelectingOne(t *testing.T) {
	opts := models.NewOptions()
	run := &mutationRun{opts: opts, exec: execConfig{mode: modeGenerate}}
	fc := &fileContext{src: ast.NewIdent("x"), absFile: "pkg.go"}
	walks := 0
	m := mutatorItem{Name: "test", Mutator: func(_ *types.Package, _ *types.Info, _ ast.Node) []mutator.Mutation {
		walks++
		return nil
	}}
	prepareMutantIdentities(run, fc, m)
	if walks != 0 {
		t.Fatal("generate-only run discovered unused stable IDs")
	}
	opts.Exec.RunMutantID = "selected"
	prepareMutantIdentities(run, fc, m)
	if walks == 0 {
		t.Fatal("selecting a stable ID must discover IDs even in generate mode")
	}
}

func TestGenerateRemembersFailureAfterSuccessfulWrite(t *testing.T) {
	var output, errors bytes.Buffer
	sink := &generateSink{stderr: &errors}
	fc := &fileContext{mutatedFile: filepath.Join(t.TempDir(), "mutant"), originalSource: []byte("x")}
	sink.admit(fc, mutago.PositionedMutation{}, 1, preparedMutation{edit: mutationEdit{start: 2, end: 2}})
	sink.admit(fc, mutago.PositionedMutation{}, 2, preparedMutation{edit: mutationEdit{start: 0, end: 1, replacement: []byte("y")}})
	run := &mutationRun{opts: models.NewOptions(), stdout: &output, stderr: &errors, runMutantIDFound: &atomic.Bool{}}
	if code := sink.finish(run, baseline.Capture(nil)); code != returnError {
		t.Fatalf("failure was forgotten: exit %d", code)
	}
}
