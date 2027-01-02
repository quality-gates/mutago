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
	edit           mutationEdit
	err            error
	checksumPrefix *prefixHash
}

// Both discovery walks must print the same edit. VisitMutations applies and
// resets all changes for one node before it asks for the next node's changes.
func visitEdits(ctx context.Context, pkg *types.Package, info *types.Info, node ast.Node, fs *token.FileSet, src []byte, m mutatorItem, visit func(capturedMutation)) {
	var layout *blockLayout
	var checksum prefixHash
	mutate := m.Mutator
	if m.Name == "statement/remove" {
		mutate = func(pkg *types.Package, info *types.Info, node ast.Node) []mutator.Mutation {
			changes := m.Mutator(pkg, info, node)
			layout = nil
			checksum = prefixHash{}
			// A position filter may leave just one of the block's edits.
			if len(changes) > 0 {
				layout = printBlockLayout(fs, node, src)
			}
			return changes
		}
	}
	_ = mutago.VisitMutations(ctx, pkg, info, node, mutate, func(change mutago.PositionedMutation) error {
		edit, ok := layout.replace(fs, change.Position)
		var err error
		if !ok {
			edit, err = captureMutationEdit(fs, change.Node, change.Start, change.End, src)
			if layout != nil && err == nil {
				edit = layout.compact(edit)
			}
		}
		visit(capturedMutation{change, edit, err, &checksum})
		return nil
	})
}

type blockLayout struct {
	block     *ast.BlockStmt
	base      mutationEdit
	firstLine int
	lines     []byteRange
	unchanged bool
}

func printBlockLayout(fs *token.FileSet, node ast.Node, src []byte) *blockLayout {
	block, ok := node.(*ast.BlockStmt)
	if ok && len(block.List) < 2 {
		return nil
	}
	base, err := captureMutationEdit(fs, node, node.Pos(), node.End(), src)
	if err != nil {
		return nil
	}
	layout := &blockLayout{block: block, base: base, unchanged: bytes.Equal(src[base.start:base.end], base.replacement)}
	if ok {
		layout.firstLine = fs.PositionFor(block.Lbrace, false).Line + 1
		layout.lines = layout.statementRanges(fs)
	}
	return layout
}

// For whole-node prints, keep only the part that differs from the
// common print. Identical replacements give the same range and text.
func (l *blockLayout) compact(edit mutationEdit) mutationEdit {
	base, text := l.base.replacement, edit.replacement
	start := 0
	for start < min(len(base), len(text)) && base[start] == text[start] {
		start++
	}
	i, j := len(base), len(text)
	for i > start && j > start && base[i-1] == text[j-1] {
		i--
		j--
	}
	edit.layout = l
	edit.span = byteRange{start, i}
	edit.replacement = bytes.Clone(text[start:j])
	return edit
}

// Flat statements on consecutive lines have independent printer output.
// Keep each span so the walk need only print the replacement statement.
func (l *blockLayout) statementRanges(fs *token.FileSet) []byteRange {
	block, first := l.block, l.firstLine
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
	rows := bytes.Split(l.base.replacement, []byte{'\n'})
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
	return lines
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
	edit := l.base
	edit.layout, edit.slot, edit.span = l, i+1, l.lines[i]
	edit.replacement = line.Bytes()
	return edit, true
}
