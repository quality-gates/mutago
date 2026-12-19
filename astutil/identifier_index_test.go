package astutil

import (
	"go/ast"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func identifierIndexNames(t *testing.T, exprs []ast.Expr) []string {
	t.Helper()
	var names []string
	for _, expr := range exprs {
		ident, ok := expr.(*ast.Ident)
		require.True(t, ok, "expected *ast.Ident, got %T", expr)
		names = append(names, ident.Name)
	}
	return names
}

func TestIdentifierIndexOutOfOrderQueriesMatchFresh(t *testing.T) {
	_, file, pkg, info := parseAndTypeCheckSource(t, `package example
func f(x int) int {
	a := x + 1
	b := a + 2
	c := b + 3
	println(a, b, c)
	return a + b + c
}`)
	stmts := file.Decls[0].(*ast.FuncDecl).Body.List

	ClearIdentifierCache()
	var reversed [][]string
	for i := len(stmts) - 1; i >= 0; i-- {
		reversed = append(reversed, identifierIndexNames(t, identifiersInStatements(pkg, info, []ast.Stmt{stmts[i]})))
	}

	ClearIdentifierCache()
	for i, stmt := range stmts {
		want := identifierIndexNames(t, identifiersInStatements(pkg, info, []ast.Stmt{stmt}))
		assert.Equal(t, want, reversed[len(stmts)-1-i], "statement %d", i)
	}
}

func TestIdentifierIndexSubrangeAfterSuperset(t *testing.T) {
	_, file, pkg, info := parseAndTypeCheckSource(t, `package example
func f(x int) int {
	a := x + 1
	b := a + 2
	return a + b
}`)
	stmts := file.Decls[0].(*ast.FuncDecl).Body.List

	ClearIdentifierCache()
	_ = identifiersInStatements(pkg, info, stmts)
	whole := identifierIndexNames(t, identifiersInStatements(pkg, info, []ast.Stmt{stmts[0]}))

	ClearIdentifierCache()
	fresh := identifierIndexNames(t, identifiersInStatements(pkg, info, []ast.Stmt{stmts[0]}))
	assert.Equal(t, fresh, whole)
}

func TestAddCoveredNegativePositions(t *testing.T) {
	idx := &identifierIndex{}
	idx.addCovered(positionRange{start: 10, end: 20})
	idx.addCovered(positionRange{start: -5, end: -3})
	assert.False(t, idx.covers(-5, -2))
	assert.True(t, idx.covers(-5, -3))
	assert.True(t, idx.covers(10, 20))
	assert.False(t, idx.covers(10, 21))
}

func TestIdentifierIndexOverlappingRanges(t *testing.T) {
	_, file, pkg, info := parseAndTypeCheckSource(t, `package example
func f(x int) int {
	a := x + 1
	b := a + 2
	c := b + 3
	println(a, b, c)
	return a + b + c
}`)
	stmts := file.Decls[0].(*ast.FuncDecl).Body.List

	ClearIdentifierCache()
	_ = identifiersInStatements(pkg, info, stmts[0:2])
	_ = identifiersInStatements(pkg, info, stmts[1:3])
	overlap := identifierIndexNames(t, identifiersInStatements(pkg, info, stmts))

	ClearIdentifierCache()
	fresh := identifierIndexNames(t, identifiersInStatements(pkg, info, stmts))
	assert.Equal(t, fresh, overlap)
}
