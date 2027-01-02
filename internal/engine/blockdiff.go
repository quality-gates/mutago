package engine

import (
	"hash"
	"strings"

	"github.com/quality-gates/mutago/v2/internal/baseline"
)

// If shared lines only match at their original positions, every match
// survives except the replaced statement. The diff is then two splices.
type blockDiff struct {
	layout                  *blockLayout
	positions               map[string]int
	removed, added          []byte
	lines                   []blockLine
	removePrefix, addPrefix prefixHash
	repeat                  *repeatedBlock
}

type blockLine struct {
	original, indent string
	removed, added   int
}

func analyzeBlock(src []byte, layout *blockLayout) blockDiff {
	base := layout.base
	left := splitDiffLines(src[base.start:base.end])
	right := splitDiffLines(base.replacement)
	fallback := blockDiff{layout: layout}
	if len(left) != len(right) || left[0] != right[0] || left[len(left)-1] != right[len(right)-1] {
		return fallback
	}
	left, right = left[1:len(left)-1], right[1:len(right)-1]
	d := blockDiff{layout: layout, positions: linePositions(left)}
	if !d.align(left, right) {
		return fallback
	}
	d.lines = make([]blockLine, len(layout.lines)+1)
	for i, span := range layout.lines {
		before, after := left[i], right[i]
		indent := after[:len(after)-(span.end-span.start)]
		d.lines[i] = blockLine{before, indent, len(d.removed), len(d.added)}
		if before != after {
			d.removed = append(append(d.removed, before...), '\n')
			d.added = append(append(d.added, after...), '\n')
		}
	}
	d.lines[len(layout.lines)] = blockLine{removed: len(d.removed), added: len(d.added)}
	return d
}

// If a printed line can match another position, the diff needs a
// traceback. Only use the one-loss walk when all matches start aligned.
func (d *blockDiff) align(left, right []string) bool {
	repeated := false
	for i, line := range right {
		if strings.HasPrefix(left[i], "-- ") || strings.HasPrefix(line, "++ ") {
			return false
		}
		if pos, shared := d.positions[line]; shared && pos != i {
			repeated = true
		}
	}
	if !repeated {
		return true
	}
	d.repeat = newRepeatedBlock(left, right)
	return d.repeat != nil
}

func linePositions(lines []string) map[string]int {
	positions := make(map[string]int, len(lines))
	for i, line := range lines {
		if _, seen := positions[line]; seen {
			positions[line] = -1
		} else {
			positions[line] = i
		}
	}
	return positions
}

func (d *blockDiff) digest(file, name string, edit mutationEdit) hash.Hash {
	if d.positions == nil {
		return nil
	}
	line, next := d.lines[edit.slot-1], d.lines[edit.slot]
	var text string
	if len(edit.replacement) > 0 {
		text = line.indent + string(edit.replacement)
	}
	if _, match := d.positions[text]; match || strings.HasPrefix(text, "++ ") {
		return nil
	}
	if d.repeat != nil {
		h := baseline.StartMutantID(file, name)
		d.repeat.write(h, edit.slot-1, text)
		return h
	}
	h := d.prefix(file, name, line, next)
	h.Write([]byte(text + "\n"))
	h.Write(d.added[next.added:])
	return h
}

func (d *blockDiff) prefix(file, name string, line, next blockLine) hash.Hash {
	if line.removed == next.removed {
		// This line used to match. Insert it into the removals.
		p := &d.removePrefix
		if p.state == nil || p.offset > line.removed {
			*p = prefixHash{state: baseline.StartMutantID(file, name)}
		}
		h := p.branch(d.removed[:line.removed])
		h.Write([]byte(line.original + "\n"))
		h.Write(d.removed[line.removed:])
		h.Write([]byte{0})
		h.Write(d.added[:line.added])
		return h
	}
	// All removals are common to these edits.
	p := &d.addPrefix
	if p.state == nil || p.offset > line.added {
		*p = prefixHash{state: baseline.StartMutantID(file, name)}
		p.state.Write(d.removed)
		p.state.Write([]byte{0})
	}
	return p.branch(d.added[:line.added])
}
