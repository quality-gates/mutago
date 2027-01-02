package engine

import (
	"bytes"
	"context"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"

	"github.com/quality-gates/mutago/v2"
	"github.com/quality-gates/mutago/v2/mutator"
)

type capturedMutation struct {
	mutago.PositionedMutation
	edit mutationEdit
	err  error
}

// Both discovery walks must print the same edit. VisitMutations applies and
// resets all changes for one node before it asks for the next node's changes.
func visitEdits(ctx context.Context, pkg *types.Package, info *types.Info, node ast.Node, fs *token.FileSet, src []byte, m mutatorItem, visit func(capturedMutation)) {
	var layout *blockLayout
	mutate := m.Mutator
	if m.Name == "statement/remove" {
		mutate = func(pkg *types.Package, info *types.Info, node ast.Node) []mutator.Mutation {
			changes := m.Mutator(pkg, info, node)
			layout = nil
			if block, ok := node.(*ast.BlockStmt); ok && len(changes) > 1 {
				layout = printBlockLayout(fs, block, src)
			}
			return changes
		}
	}
	_ = mutago.VisitMutations(ctx, pkg, info, node, mutate, func(change mutago.PositionedMutation) error {
		edit, ok := layout.replace(fs, change.Position)
		var err error
		if !ok {
			edit, err = captureMutationEdit(fs, change.Node, change.Start, change.End, src)
		}
		visit(capturedMutation{change, edit, err})
		return nil
	})
}

type blockLayout struct {
	block     *ast.BlockStmt
	base      mutationEdit
	firstLine int
	lines     []byteRange
}

// Flat statements on consecutive lines have independent printer output.
// Print the enclosing block once, including its indentation, and keep the
// span of each statement. Other layouts use the whole-node printer.
func printBlockLayout(fs *token.FileSet, block *ast.BlockStmt, src []byte) *blockLayout {
	first := fs.PositionFor(block.Lbrace, false).Line + 1
	for i, stmt := range block.List {
		switch stmt.(type) {
		case *ast.AssignStmt, *ast.IncDecStmt, *ast.ExprStmt:
		default:
			return nil
		}
		if fs.PositionFor(stmt.Pos(), false).Line != first+i || fs.PositionFor(stmt.End()-1, false).Line != first+i {
			return nil
		}
	}
	base, err := captureMutationEdit(fs, block, block.Pos(), block.End(), src)
	if err != nil {
		return nil
	}
	rows := bytes.Split(base.replacement, []byte{'\n'})
	if len(rows) != len(block.List)+2 {
		return nil
	}
	lines := make([]byteRange, len(block.List))
	offset := len(rows[0]) + 1
	for i, line := range rows[1 : len(rows)-1] {
		end := offset + len(line)
		lines[i] = byteRange{end - len(bytes.TrimLeft(line, " \t")), end}
		offset = end + 1
	}
	return &blockLayout{block, base, first, lines}
}

func (l *blockLayout) replace(fs *token.FileSet, pos token.Pos) (mutationEdit, bool) {
	if l == nil {
		return mutationEdit{}, false
	}
	i := fs.PositionFor(pos, false).Line - l.firstLine
	if i < 0 || i >= len(l.lines) {
		return mutationEdit{}, false
	}
	// An empty statement disappears and can change adjacent line breaks.
	stmt, ok := l.block.List[i].(*ast.AssignStmt)
	if !ok {
		return mutationEdit{}, false
	}
	var line bytes.Buffer
	if printer.Fprint(&line, fs, stmt) != nil || bytes.IndexByte(line.Bytes(), '\n') >= 0 {
		return mutationEdit{}, false
	}
	span := l.lines[i]
	patch := mutationEdit{start: span.start, end: span.end, replacement: line.Bytes()}
	edit := l.base
	var err error
	edit.replacement, err = patch.materialize(l.base.replacement)
	return edit, err == nil
}
