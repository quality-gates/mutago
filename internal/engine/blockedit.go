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

// VisitMutations applies and resets all changes for one node before
// it asks for the next node's changes.
func visitEdits(ctx context.Context, pkg *types.Package, info *types.Info, node ast.Node, fs *token.FileSet, src []byte, m mutatorItem, visit func(capturedMutation)) {
	var layout *blockLayout
	var checksum prefixHash
	mutate := m.Mutator
	if m.Name == "statement/remove" {
		mutate = func(pkg *types.Package, info *types.Info, node ast.Node) []mutator.Mutation {
			changes := m.Mutator(pkg, info, node)
			layout = nil
			checksum = prefixHash{}
			if len(changes) > 0 {
				layout = printBlockLayout(fs, node, src, len(changes) == 1)
			}
			return changes
		}
	}
	_ = mutago.VisitMutations(ctx, pkg, info, node, mutate, func(change mutago.PositionedMutation) error {
		edit, err := layout.capture(fs, change, src)
		visit(capturedMutation{change, edit, err, &checksum})
		return nil
	})
}

type blockLayout struct {
	block     *ast.BlockStmt
	base      mutationEdit
	firstLine int
	lines     []blockRow
	unchanged bool
	canBlank  bool
	single    bool
}

func (l *blockLayout) capture(fs *token.FileSet, change mutago.PositionedMutation, src []byte) (mutationEdit, error) {
	row, ok := l.replace(fs, change.Position)
	if ok && !l.single {
		return row, nil
	}
	whole, err := captureMutationEdit(fs, change.Node, change.Start, change.End, src)
	if err != nil || l == nil {
		return whole, err
	}
	// A filter can leave one edit. The original printer used the whole
	// node then. Reuse the unfiltered row key only for identical bytes.
	if ok && bytes.Equal(whole.replacement, row.splice(nil, nil)) {
		return row, nil
	}
	return l.compact(whole), nil
}

func printBlockLayout(fs *token.FileSet, node ast.Node, src []byte, single bool) *blockLayout {
	block, ok := node.(*ast.BlockStmt)
	if ok && len(block.List) < 2 {
		return nil
	}
	base, err := captureMutationEdit(fs, node, node.Pos(), node.End(), src)
	if err != nil {
		return nil
	}
	layout := &blockLayout{block: block, base: base, single: single, unchanged: bytes.Equal(src[base.start:base.end], base.replacement)}
	if !ok {
		return layout
	}
	layout.firstLine = fs.PositionFor(block.Lbrace, false).Line + 1
	rows := bytes.Split(base.replacement, []byte{'\n'})
	// Preserve the original consecutive-row assignment splice even when
	// a form feed in a literal makes the printer consume a blank line.
	consecutive := len(rows) == len(block.List)+2
	regular := bytes.IndexByte(base.replacement, '\f') < 0 && len(rows) == fs.PositionFor(block.Rbrace, false).Line-layout.firstLine+2
	if consecutive || regular {
		layout.lines = layout.statementRanges(fs, rows)
		layout.canBlank = consecutive && regular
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

type blockRow struct {
	byteRange
	stmt int
}

// Map statements to physical rows. Only use the print if it kept every
// statement on its own row and preserved the gaps between statements.
func (l *blockLayout) statementRanges(fs *token.FileSet, rows [][]byte) []blockRow {
	if len(rows) < len(l.block.List)+2 {
		return nil
	}
	lines := make([]blockRow, len(rows)-2)
	offset := len(rows[0]) + 1
	index := 0
	for i, row := range rows[1 : len(rows)-1] {
		end := offset + len(row)
		if len(row) > 0 {
			if index >= len(l.block.List) || !flatStatement(fs, l.block.List[index], l.firstLine+i) {
				return nil
			}
			start := end - len(bytes.TrimLeft(row, " \t"))
			lines[i] = blockRow{byteRange{start, end}, index}
			index++
		}
		offset = end + 1
	}
	if index != len(l.block.List) {
		return nil
	}
	return lines
}

func flatStatement(fs *token.FileSet, stmt ast.Stmt, line int) bool {
	switch stmt.(type) {
	case *ast.AssignStmt, *ast.IncDecStmt, *ast.ExprStmt:
		return fs.PositionFor(stmt.Pos(), false).Line == line && fs.PositionFor(stmt.End()-1, false).Line == line
	}
	return false
}

func (l *blockLayout) replace(fs *token.FileSet, pos token.Pos) (mutationEdit, bool) {
	if l == nil {
		return mutationEdit{}, false
	}
	i := fs.PositionFor(pos, false).Line - l.firstLine
	if i < 0 || i >= len(l.lines) {
		return mutationEdit{}, false
	}
	row := l.lines[i]
	edit := l.base
	edit.layout, edit.slot, edit.span = l, i+1, row.byteRange
	switch stmt := l.block.List[row.stmt].(type) {
	case *ast.AssignStmt:
		var line bytes.Buffer
		if printer.Fprint(&line, fs, stmt) != nil || bytes.IndexByte(line.Bytes(), '\n') >= 0 {
			return mutationEdit{}, false
		}
		edit.replacement = line.Bytes()
	case *ast.EmptyStmt:
		// The printer leaves a blank row without indentation. Existing
		// blank rows can merge with it, so print those blocks as a whole.
		if !l.canBlank {
			return mutationEdit{}, false
		}
		edit.span.start = bytes.LastIndexByte(l.base.replacement[:row.start], '\n') + 1
		edit.replacement = nil
	default:
		return mutationEdit{}, false
	}
	return edit, true
}
