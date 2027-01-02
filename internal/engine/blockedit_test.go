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

	"github.com/quality-gates/mutago/v2/internal/annotation"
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
		"    _ = \"\f\"\n    println(1)\n    println(2)\n",
		"    _ = `\f`\n    println(1)\n    println(2)\n",
		"    println(1)\n    println(2)\n",
		"    println(1)\n\n    println(2)\n    println(3)\n",
		"    println(1)\n    println(2)\n    println(3)\n",
		"    x++\n\n    x++\n    y++\n\n    y--\n",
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

func TestFilteredStatementKeepsOriginalOccurrence(t *testing.T) {
	// Pin the second occurrence and blacklist key from the prior release.
	checkReleasedEdit(t, true, "package p\nfunc f(x int) {\n\tx++\n\tx++\n}\n",
		"package p\nfunc f(x int) {\n\tx++\n\t_ = x\n}\n",
		"9c14ae67699c34490be6a403e1d5e4c6", "23d79057fac9fba630e3147ea3c83bf3")
}

func TestFormFeedPreservesReleasedLayout(t *testing.T) {
	// A literal form feed counts as a newline to go/printer. The released
	// multi-edit splice therefore omitted the blank row before the brace,
	// while a single edit used the whole printer and kept it.
	const start = "package p\nfunc f(x string) {\n\tx = \"a\"\n"
	checkReleasedEdit(t, false, start+"\tx = \"\f\"\n\n}\n", start+"\t_ = x\n}\n",
		"9cb9159ba756b71a9851f10ca5dc6892", "49e13f38e329d3d20e3101a5cae958b8")
	checkReleasedEdit(t, false, start+"\tx = `\f`\n\n}\n", start+"\t_ = x\n}\n",
		"6b69fef2e26204007b394dcf1ab35bd6", "7a28ad000dab6d838971b5ee35fef747")
	const single = "package p\nfunc f(x string) {\n\t_ = \"a\"\n"
	checkReleasedEdit(t, false, single+"\tx = \"\f\"\n\n}\n", single+"\t_ = x\n\n}\n",
		"9e2d929f18a497633c21b6f8ebed3354", "8a42fe3017b5730e46e68a1f62598c2d")
	checkReleasedEdit(t, false, single+"\tx = `\f`\n\n}\n", single+"\t_ = x\n\n}\n",
		"4f077caab22939cd9451fefc3a1a3387", "4504c39988e664dd9e734a16e2fb791c")

	// Filtering down to one edit also used the whole printer. Its different
	// bytes did not match an ID from the unfiltered discovery walk.
	checkReleasedEdit(t, true, start+"\tx = \"\f\"\n\n}\n", start+"\t_ = x\n\n}\n",
		"", "fef6ac76a9c834dd43cb35102fe1623f")
	checkReleasedEdit(t, true, start+"\tx = `\f`\n\n}\n", start+"\t_ = x\n\n}\n",
		"", "9cb35ffb112d13527d07eb3faa28f4c1")
}

func checkReleasedEdit(t *testing.T, filtered bool, text, expected, want, checksum string) {
	t.Helper()
	src := []byte(text)
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "f.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Defs: make(map[*ast.Ident]types.Object), Uses: make(map[*ast.Ident]types.Object)}
	pkg, err := new(types.Config).Check("p", fs, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}
	m := mutatorItem{Name: "statement/remove", Mutator: statement.MutatorRemoveStatement}
	ids := mutantIdentities(pkg, info, fs, file, src, "f.go", m.Name, m.Mutator)
	if filtered {
		m.Mutator = annotation.DecoratorFilter(m.Mutator, m.Name, skipLine{fs, 3})
	}
	found := false
	visitEdits(context.Background(), pkg, info, file, fs, src, m, func(c capturedMutation) {
		if fs.Position(c.Position).Line != 4 {
			if filtered {
				t.Fatal("filter kept the first statement")
			}
			return
		}
		got, err := c.edit.materialize(src)
		if err != nil || string(got) != expected {
			t.Errorf("edit: %q, %v; want %q", got, err, expected)
		}
		id, present := ids[c.edit.key()]
		if present != (want != "") || id != want || c.checksum("f.go", src) != checksum {
			t.Errorf("got ID %q (present: %t), checksum %s; want %q, %s", id, present, c.checksum("f.go", src), want, checksum)
		}
		found = true
	})
	if !found {
		t.Fatal("filter removed both statements")
	}
}

type skipLine struct {
	fs   *token.FileSet
	line int
}

func (f skipLine) ShouldSkip(n ast.Node, name string) bool {
	return f.ShouldSkipPosition(n.Pos(), name)
}
func (f skipLine) ShouldSkipPosition(pos token.Pos, _ string) bool {
	return f.fs.Position(pos).Line == f.line
}
