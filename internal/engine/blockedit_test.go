package engine

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/quality-gates/mutago/v2/mutator/statement"
)

func TestStatementEditsMatchWholeBlockPrinter(t *testing.T) {
	for _, body := range []string{
		"    x += 1\n\t\tx++\n    x += 1\n",
		"    x,y = y,x\n    println(`text`, x) // comment\n    x += y\n",
		"    println(1)\n    x++\n    y--\n",
		"    x++; y--\n    x++\n",
		"    x++\n\n    x += y\n",
		"    println(`a\nb`)\n    x++\n    y++\n",
		"    if x > y { x++ }\n    y--\n    x++\n",
	} {
		src := []byte("package p\nfunc f(x,y int) {\n  if x > 0 {\n" + body + "  }\n}\n")
		fs := token.NewFileSet()
		file, err := parser.ParseFile(fs, "fixture.go", src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		info := &types.Info{Defs: make(map[*ast.Ident]types.Object), Uses: make(map[*ast.Ident]types.Object)}
		pkg, err := new(types.Config).Check("p", fs, []*ast.File{file}, info)
		if err != nil {
			t.Fatal(err)
		}
		seen := false
		m := mutatorItem{Name: "statement/remove", Mutator: statement.MutatorRemoveStatement}
		visitEdits(context.Background(), pkg, info, file, fs, src, m, func(change capturedMutation) {
			seen = true
			want, err := captureMutationEdit(fs, change.Node, change.Start, change.End, src)
			if err != nil || change.err != nil {
				t.Fatalf("capture: %v, whole block: %v", change.err, err)
			}
			got := change.edit
			if got.start != want.start || got.end != want.end || !bytes.Equal(got.replacement, want.replacement) {
				t.Errorf("%q at %v: got %q, want %q", body, fs.Position(change.Position), got.replacement, want.replacement)
			}
		})
		if !seen {
			t.Fatalf("no statement edits for %q", body)
		}
	}
}
