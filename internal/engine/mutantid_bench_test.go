package engine

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/quality-gates/mutago/v2/mutator/statement"
)

func BenchmarkWideBlockIdentities(b *testing.B) {
	for _, size := range []int{100, 200, 400, 800} {
		b.Run(fmt.Sprintf("spaces/%d", size), func(b *testing.B) {
			benchmarkWideBlockIdentities(b, size, "spaces")
		})
		b.Run(fmt.Sprintf("repeated/%d", size), func(b *testing.B) {
			benchmarkWideBlockIdentities(b, size, "repeated")
		})
	}
	b.Run("mixed/800", func(b *testing.B) {
		benchmarkWideBlockIdentities(b, 800, "mixed")
	})
}

func benchmarkWideBlockIdentities(b *testing.B, size int, style string) {
	mixedIndent := style != "spaces"
	outerIndent := "  "
	if mixedIndent {
		outerIndent = "\t"
	}
	var s strings.Builder
	fmt.Fprintf(&s, "package fixture\n\nfunc Sum(x int) int {\n%sif x > 0 {\n", outerIndent)
	for i := range size {
		indent := "    "
		if mixedIndent && i%2 == 1 && i < size-1 {
			indent = "\t\t"
		}
		operand := i + 1
		if style == "repeated" {
			operand = i%3 + 1
		}
		fmt.Fprintf(&s, "%sx += %d\n", indent, operand)
	}
	fmt.Fprintf(&s, "%s}\n%sreturn x\n}\n", outerIndent, outerIndent)
	src := []byte(s.String())
	fset := token.NewFileSet()
	file, err := goparser.ParseFile(fset, "fixture.go", src, 0)
	if err != nil {
		b.Fatal(err)
	}
	info := &types.Info{
		Types:  make(map[ast.Expr]types.TypeAndValue),
		Defs:   make(map[*ast.Ident]types.Object),
		Uses:   make(map[*ast.Ident]types.Object),
		Scopes: make(map[ast.Node]*types.Scope),
	}
	pkg, err := new(types.Config).Check("fixture", fset, []*ast.File{file}, info)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		ids := mutantIdentities(pkg, info, fset, file, src, "fixture.go", "statement/remove", statement.MutatorRemoveStatement)
		if len(ids) != size {
			b.Fatalf("got %d IDs, want %d", len(ids), size)
		}
	}
}
