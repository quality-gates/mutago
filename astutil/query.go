package astutil

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"sync"
)

// IdentifiersInStatement returns all identifiers with their found in a statement.
func IdentifiersInStatement(pkg *types.Package, info *types.Info, stmt ast.Stmt) []ast.Expr {
	return identifiersInStatements(pkg, info, []ast.Stmt{stmt})
}

func identifiersInStatements(pkg *types.Package, info *types.Info, stmts []ast.Stmt) []ast.Expr {
	_ = pkg
	return indexes.Identifier(info).Query(info, stmts)
}

type identifierEvent struct {
	pos    token.Pos
	expr   ast.Expr
	object types.Object
}

type definitionEvent struct {
	pos    token.Pos
	object types.Object
}

type positionRange struct{ start, end token.Pos }

type identifierIndex struct {
	mu            sync.Mutex
	events        []identifierEvent
	defs          []definitionEvent
	covered       []positionRange
	coveredMaxEnd []token.Pos
	seenNodes     map[ast.Node]struct{}
	seenDefs      map[*ast.Ident]struct{}
}

// ClearIdentifierCache releases per-type-check identifier indexes between runs.
func ClearIdentifierCache() {
	indexes.Clear()
}

func (idx *identifierIndex) Query(info *types.Info, stmts []ast.Stmt) []ast.Expr {
	if len(stmts) == 0 {
		return nil
	}
	start, end := stmts[0].Pos(), stmts[len(stmts)-1].End()
	idx.mu.Lock()
	defer idx.mu.Unlock()
	idx.ensure(info, stmts, start, end)
	return idx.results(info, start, end)
}

func (idx *identifierIndex) ensure(info *types.Info, stmts []ast.Stmt, start, end token.Pos) {
	if !idx.covers(start, end) {
		for _, stmt := range stmts {
			idx.collect(info, stmt)
		}
		idx.addCovered(positionRange{start: start, end: end})
	}
}

func (idx *identifierIndex) results(info *types.Info, start, end token.Pos) []ast.Expr {
	excluded := make(map[types.Object]struct{})
	defStart := sort.Search(len(idx.defs), func(i int) bool { return idx.defs[i].pos >= start })
	for i := defStart; i < len(idx.defs) && idx.defs[i].pos <= end; i++ {
		excluded[idx.defs[i].object] = struct{}{}
	}
	eventStart := sort.Search(len(idx.events), func(i int) bool { return idx.events[i].pos >= start })
	result := make([]ast.Expr, 0)
	for i := eventStart; i < len(idx.events) && idx.events[i].pos <= end; i++ {
		event := idx.events[i]
		if _, skip := excluded[event.object]; skip {
			continue
		}
		if expr := cloneIdentifierEvent(info, event.expr); expr != nil {
			result = append(result, expr)
		}
	}
	return result
}

func cloneIdentifierEvent(info *types.Info, expr ast.Expr) ast.Expr {
	switch expr := expr.(type) {
	case *ast.Ident:
		return &ast.Ident{Name: expr.Name}
	case *ast.SelectorExpr:
		if isUnusableSelector(info, expr) {
			return nil
		}
		selector := cloneSelector(expr)
		if shouldInitializeSelector(info, expr) {
			return &ast.CompositeLit{Type: selector}
		}
		return selector
	default:
		return nil
	}
}

// addCovered records a collected range, keeping covered sorted by start
// and coveredMaxEnd[i] as the largest end among covered[0..i].
func (idx *identifierIndex) addCovered(r positionRange) {
	if n := len(idx.covered); n == 0 || r.start >= idx.covered[n-1].start {
		idx.covered = append(idx.covered, r)
		maxEnd := r.end
		if n > 0 && idx.coveredMaxEnd[n-1] > maxEnd {
			maxEnd = idx.coveredMaxEnd[n-1]
		}
		idx.coveredMaxEnd = append(idx.coveredMaxEnd, maxEnd)
		return
	}
	i := sort.Search(len(idx.covered), func(j int) bool { return idx.covered[j].start > r.start })
	idx.covered = append(idx.covered, positionRange{})
	copy(idx.covered[i+1:], idx.covered[i:])
	idx.covered[i] = r
	idx.coveredMaxEnd = append(idx.coveredMaxEnd, 0)
	copy(idx.coveredMaxEnd[i+1:], idx.coveredMaxEnd[i:])
	maxEnd := idx.covered[i].end
	if i > 0 && idx.coveredMaxEnd[i-1] > maxEnd {
		maxEnd = idx.coveredMaxEnd[i-1]
	}
	for j := i; j < len(idx.covered); j++ {
		if idx.covered[j].end > maxEnd {
			maxEnd = idx.covered[j].end
		}
		idx.coveredMaxEnd[j] = maxEnd
	}
}

func (idx *identifierIndex) covers(start, end token.Pos) bool {
	i := sort.Search(len(idx.covered), func(j int) bool { return idx.covered[j].start > start }) - 1
	return i >= 0 && idx.coveredMaxEnd[i] >= end
}

// insertEvent keeps events sorted by position. Statements are usually
// queried in source order, so the tail append covers the common case.
func (idx *identifierIndex) insertEvent(e identifierEvent) {
	if n := len(idx.events); n == 0 || e.pos >= idx.events[n-1].pos {
		idx.events = append(idx.events, e)
		return
	}
	i := sort.Search(len(idx.events), func(j int) bool { return idx.events[j].pos > e.pos })
	idx.events = append(idx.events, identifierEvent{})
	copy(idx.events[i+1:], idx.events[i:])
	idx.events[i] = e
}

func (idx *identifierIndex) insertDef(d definitionEvent) {
	if n := len(idx.defs); n == 0 || d.pos >= idx.defs[n-1].pos {
		idx.defs = append(idx.defs, d)
		return
	}
	i := sort.Search(len(idx.defs), func(j int) bool { return idx.defs[j].pos > d.pos })
	idx.defs = append(idx.defs, definitionEvent{})
	copy(idx.defs[i+1:], idx.defs[i:])
	idx.defs[i] = d
}

func (idx *identifierIndex) collect(info *types.Info, root ast.Node) {
	ast.Inspect(root, func(node ast.Node) bool {
		return idx.collectNode(info, node)
	})
}

func (idx *identifierIndex) collectNode(info *types.Info, node ast.Node) bool {
	switch node := node.(type) {
	case *ast.SelectorExpr:
		return idx.collectSelector(info, node)
	case *ast.Ident:
		idx.collectDefinition(info, node)
		idx.collectIdentifier(info, node)
		return false
	default:
		return true
	}
}

func (idx *identifierIndex) collectSelector(info *types.Info, selector *ast.SelectorExpr) bool {
	if selector.Sel == nil || !checkForSelectorExpr(selector) || isUnusableSelector(info, selector) {
		return true
	}
	if _, seen := idx.seenNodes[selector]; seen {
		return false
	}
	var object types.Object
	if root := selectorRoot(selector); root != nil {
		object = info.Uses[root]
	}
	idx.insertEvent(identifierEvent{pos: selector.Pos(), expr: selector, object: object})
	idx.seenNodes[selector] = struct{}{}
	return false
}

func (idx *identifierIndex) collectDefinition(info *types.Info, ident *ast.Ident) {
	object, ok := info.Defs[ident]
	if !ok {
		return
	}
	if _, variable := object.(*types.Var); !variable {
		return
	}
	if _, seen := idx.seenDefs[ident]; seen {
		return
	}
	idx.insertDef(definitionEvent{pos: ident.Pos(), object: object})
	idx.seenDefs[ident] = struct{}{}
}

func (idx *identifierIndex) collectIdentifier(info *types.Info, ident *ast.Ident) {
	if ident.Name == "_" || token.Lookup(ident.Name) != token.IDENT {
		return
	}
	object, ok := info.Uses[ident]
	variable, variableUse := object.(*types.Var)
	if !ok || !variableUse || variable.IsField() {
		return
	}
	if _, seen := idx.seenNodes[ident]; seen {
		return
	}
	idx.insertEvent(identifierEvent{pos: ident.Pos(), expr: ident, object: object})
	idx.seenNodes[ident] = struct{}{}
}

type identifierWalker struct {
	identifiers []ast.Expr
	info        *types.Info
	excluded    map[types.Object]struct{}
}

func variableDefinitions(info *types.Info, stmts []ast.Stmt) map[types.Object]struct{} {
	definitions := make(map[types.Object]struct{})
	for _, stmt := range stmts {
		ast.Inspect(stmt, func(node ast.Node) bool {
			ident, ok := node.(*ast.Ident)
			if !ok {
				return true
			}

			object, ok := info.Defs[ident]
			if !ok {
				return true
			}
			if _, ok := object.(*types.Var); ok {
				definitions[object] = struct{}{}
			}

			return true
		})
	}

	return definitions
}

func checkForSelectorExpr(node ast.Expr) bool {
	switch n := node.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return checkForSelectorExpr(n.X)
	}

	return false
}

func (w *identifierWalker) Visit(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.Ident:
		return w.visitIdent(n)
	case *ast.SelectorExpr:
		return w.visitSelector(n)
	}

	return w
}

// visitIdent records variable identifiers, skipping the blank identifier,
// keywords, and non-variable uses.
func (w *identifierWalker) visitIdent(n *ast.Ident) ast.Visitor {
	if n.Name == "_" {
		return nil
	}

	if token.Lookup(n.Name) != token.IDENT {
		return nil
	}

	if _, ok := w.info.Defs[n]; ok {
		return nil
	}

	obj, ok := w.info.Uses[n]
	if !ok {
		return nil
	}
	variable, ok := obj.(*types.Var)
	if !ok || variable.IsField() {
		return nil
	}
	if _, ok := w.excluded[obj]; ok {
		return nil
	}

	w.identifiers = append(w.identifiers, &ast.Ident{
		Name: n.Name,
	})

	return nil
}

// visitSelector records selector expressions, wrapping composite types in a
// composite literal so they can be instantiated.
func (w *identifierWalker) visitSelector(n *ast.SelectorExpr) ast.Visitor {
	if n.Sel == nil || !checkForSelectorExpr(n) || isUnusableSelector(w.info, n) {
		return w
	}
	if root := selectorRoot(n); root != nil {
		if obj, ok := w.info.Uses[root]; ok {
			if _, excluded := w.excluded[obj]; excluded {
				return nil
			}
		}
	}

	selector := cloneSelector(n)
	if w.shouldInitialize(n) {
		w.identifiers = append(w.identifiers, &ast.CompositeLit{
			Type: selector,
		})

		return nil
	}

	w.identifiers = append(w.identifiers, selector)

	return nil
}

func selectorRoot(expr ast.Expr) *ast.Ident {
	switch n := expr.(type) {
	case *ast.Ident:
		return n
	case *ast.SelectorExpr:
		return selectorRoot(n.X)
	default:
		return nil
	}
}

func cloneSelector(n *ast.SelectorExpr) *ast.SelectorExpr {
	cloned := &ast.SelectorExpr{
		Sel: &ast.Ident{Name: n.Sel.Name},
	}
	switch x := n.X.(type) {
	case *ast.Ident:
		cloned.X = &ast.Ident{Name: x.Name}
	case *ast.SelectorExpr:
		cloned.X = cloneSelector(x)
	}

	return cloned
}

// shouldInitialize reports whether the selector refers to a composite type
// (array, map, slice, or struct) that needs a composite literal.
func (w *identifierWalker) shouldInitialize(n *ast.SelectorExpr) bool {
	return shouldInitializeSelector(w.info, n)
}

func shouldInitializeSelector(info *types.Info, n *ast.SelectorExpr) bool {
	if n == nil || n.Sel == nil || info == nil {
		return false
	}

	obj, ok := info.Uses[n.Sel]
	if !ok {
		return false
	}

	if _, isType := obj.(*types.TypeName); !isType {
		return false
	}

	if isGenericType(obj.Type()) {
		return false
	}

	switch obj.Type().Underlying().(type) {
	case *types.Array, *types.Map, *types.Slice, *types.Struct:
		return true
	}

	return false
}

func isGenericType(t types.Type) bool {
	if t == nil {
		return false
	}
	if alias, ok := t.(*types.Alias); ok {
		if alias.TypeParams() != nil && alias.TypeParams().Len() > 0 {
			return true
		}
	}
	if named, ok := types.Unalias(t).(*types.Named); ok {
		return named.TypeParams() != nil && named.TypeParams().Len() > 0
	}
	return false
}

func isGenericFunc(obj types.Object) bool {
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.TypeParams() != nil && sig.TypeParams().Len() > 0
}

func isUnusableSelector(info *types.Info, n *ast.SelectorExpr) bool {
	if n == nil || n.Sel == nil || info == nil {
		return false
	}
	obj, ok := info.Uses[n.Sel]
	if !ok {
		return false
	}
	if _, isType := obj.(*types.TypeName); isType {
		return !shouldInitializeSelector(info, n)
	}
	return isGenericFunc(obj)
}

// Functions returns all found functions.
func Functions(n ast.Node) []*ast.FuncDecl {
	w := &functionWalker{}

	ast.Walk(w, n)

	return w.functions
}

type functionWalker struct {
	functions []*ast.FuncDecl
}

func (w *functionWalker) Visit(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.FuncDecl:
		w.functions = append(w.functions, n)

		return nil
	}

	return w
}
