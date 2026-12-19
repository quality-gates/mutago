package astutil

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

func identifierIndexBenchSource(n int) string {
	var b strings.Builder
	b.WriteString("package example\n\nimport \"strings\"\n\nfunc f() int {\n\ttotal := 0\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "\ts%d := strings.TrimSpace(\"x%d\")\n", i, i)
		fmt.Fprintf(&b, "\ttotal = total + len(s%d)\n", i)
	}
	b.WriteString("\treturn total\n}\n")
	return b.String()
}

func identifierIndexBenchSetup(b *testing.B, n int) (*types.Package, *types.Info, []ast.Stmt) {
	b.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "example.go", identifierIndexBenchSource(n), 0)
	if err != nil {
		b.Fatal(err)
	}
	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Scopes:     make(map[ast.Node]*types.Scope),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	pkg, err := (&types.Config{Importer: importer.Default()}).Check("example", fset, []*ast.File{file}, info)
	if err != nil {
		b.Fatal(err)
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			return pkg, info, fn.Body.List
		}
	}
	b.Fatal("no function declaration")
	return nil, nil, nil
}

func BenchmarkIdentifierIndexPerStatement(b *testing.B) {
	for _, n := range []int{400, 1600, 6400} {
		pkg, info, stmts := identifierIndexBenchSetup(b, n)
		b.Run(fmt.Sprintf("N=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				ClearIdentifierCache()
				for _, stmt := range stmts {
					_ = identifiersInStatements(pkg, info, []ast.Stmt{stmt})
				}
			}
		})
	}
}

func BenchmarkIdentifierIndexWholeBlock(b *testing.B) {
	for _, n := range []int{400, 1600, 6400} {
		pkg, info, stmts := identifierIndexBenchSetup(b, n)
		b.Run(fmt.Sprintf("N=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				ClearIdentifierCache()
				_ = identifiersInStatements(pkg, info, stmts)
			}
		})
	}
}
