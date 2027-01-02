package engine

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/quality-gates/mutago/v2/internal/baseline"
	"github.com/quality-gates/mutago/v2/mutator/statement"
)

// Diff header lookalikes hash to the same ID, but distinct changes must
// still have independent occurrence counts, including on a second visit.
func TestMutantIDHeaderLookalikes(t *testing.T) {
	src := []byte("-- first\n-- second\n-- first\n-- second\n")
	walk := identityWalk{original: src, file: "file.go", name: "replace", seen: make(map[string]*occurrence)}
	start := 0
	for i, line := range []string{"-- first", "-- second", "-- first", "-- second"} {
		edit := mutationEdit{start: start, end: start + len(line), replacement: []byte("++ new")}
		want := baseline.MutantIDAt("file.go", "replace", "-"+line+"\n+++ new\n", i/2)
		if got := walk.identity(edit); got != want {
			t.Fatalf("edit %d: got %s, want %s", i, got, want)
		}
		start = edit.end + 1
	}
}

func TestStatementEditsMatchWholeBlockPrinter(t *testing.T) {
	for _, body := range []string{
		"    x += 1\n\t\tx++\n    x += 1\n",
		strings.Repeat("  \tx += 1\n", 12),
		strings.Repeat("    x += 1\n  \tx += 2\n    x += 3\n  \tx += 1\n    x += 2\n  \tx += 3\n", 4) + "    x++\n",
		"    x++\n  \tx--\n    x += 1\n  \ty--\n",
		"  \t_ = x\n    x += 1\n  \tx++\n",
		"    x++\r\n  \ty++\r\n",
		"    switch x {case 1: x++; y++}\n    y++\n",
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
		ids := mutantIdentities(pkg, info, fs, file, src, "fixture.go", m.Name, m.Mutator)
		occurrences := make(map[string]int)
		byText := make(map[string]string)
		visitEdits(context.Background(), pkg, info, file, fs, src, m, func(change capturedMutation) {
			seen = true
			want, err := captureMutationEdit(fs, change.Node, change.Start, change.End, src)
			if err != nil || change.err != nil {
				t.Fatalf("capture: %v, whole block: %v", change.err, err)
			}
			got := change.edit
			text := got.splice(nil, nil)
			if got.start != want.start || got.end != want.end || !bytes.Equal(text, want.replacement) {
				t.Errorf("%q at %v: got %q, want %q", body, fs.Position(change.Position), text, want.replacement)
			}
			checksum := change.checksum("fixture.go", src)
			if checksum != (capturedMutation{edit: want}).checksum("fixture.go", src) {
				t.Errorf("checksum mismatch for %q at %v", body, fs.Position(change.Position))
			}
			if _, duplicate := byText[checksum]; !duplicate {
				whole := string(src[:want.start]) + string(want.replacement) + string(src[want.end:])
				diff := formatChangedLines(legacyChangedLines(string(src), whole))
				byText[checksum] = baseline.MutantIDAt("fixture.go", m.Name, diff, occurrences[diff])
				occurrences[diff]++
			}
			if id := ids[got.key()]; id != byText[checksum] {
				t.Errorf("%q at %v: got ID %s, want %s", body, fs.Position(change.Position), id, byText[checksum])
			}
		})
		if !seen {
			t.Fatalf("no statement edits for %q", body)
		}
	}
}
