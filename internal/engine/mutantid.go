package engine

import (
	"bytes"
	"context"
	"go/ast"
	"go/token"
	"go/types"
	"hash"
	"math/bits"
	"slices"
	"strings"

	"github.com/quality-gates/mutago/v2/internal/baseline"
	"github.com/quality-gates/mutago/v2/mutator"
)

// mutantIdentities returns the stable ID of every edit mutator m makes in file,
// keyed by mutationEdit.key.
//
// An ID hashes the changed line text (baseline.MutantIDAt), so it survives
// line shifts. Edits with the same text are told apart by their occurrence
// index in source order. The index counts every edit of m in the whole file,
// before annotations, --match, scope rules, and cross-mutator dedup drop any,
// so a filtered or single-mutator run gives an edit the same ID as a full run.
func mutantIdentities(pkg *types.Package, info *types.Info, fset *token.FileSet, file ast.Node, original []byte, relFile, mutatorName string, m mutator.Mutator) map[editKey]string {
	ids := make(map[editKey]string)
	walk := identityWalk{original: original, file: relFile, name: mutatorName, seen: make(map[string]*occurrence)}
	item := mutatorItem{Name: mutatorName, Mutator: m}
	visitEdits(context.Background(), pkg, info, file, fset, original, item, func(change capturedMutation) {
		if change.err != nil {
			return // The filtered walk reports capture failures.
		}
		key := change.edit.key()
		if _, dup := ids[key]; !dup {
			ids[key] = walk.identity(change.edit)
		}
	})
	return ids
}

type identityWalk struct {
	original   []byte
	file, name string
	seen       map[string]*occurrence
	body       []byte
	block      blockDiff
}

type occurrence struct {
	edit  mutationEdit
	count int
	next  *occurrence
}

func (w *identityWalk) identity(edit mutationEdit) string {
	h := w.digest(edit)
	id := baseline.FinishMutantID(h, 0)
	first := w.seen[id]
	// The hash narrows the search, but only exact changes share a count.
	// Keep one edit per group instead of the full diff for every statement.
	if first != nil {
		removed, added := editChangedLines(w.original, edit)
		for group := first; group != nil; group = group.next {
			r, a := editChangedLines(w.original, group.edit)
			if slices.Equal(removed, r) && slices.Equal(added, a) {
				group.count++
				return baseline.FinishMutantID(h, group.count)
			}
		}
	}
	w.seen[id] = &occurrence{edit: edit, next: first}
	return id
}

func (w *identityWalk) digest(edit mutationEdit) hash.Hash {
	if edit.slot != 0 && !edit.layout.unchanged {
		if w.block.layout != edit.layout {
			w.block = analyzeBlock(w.original, edit.layout)
		}
		if h := w.block.digest(w.file, w.name, edit); h != nil {
			return h
		}
	}
	removed, added := editChangedLines(w.original, edit)
	w.body = appendLines(w.body[:0], removed, "-- ")
	w.body = appendLines(append(w.body, 0), added, "++ ")
	h := baseline.StartMutantID(w.file, w.name)
	h.Write(w.body)
	return h
}

// MutantIDAt skips lines that look like unified diff headers, even when
// the marker and the start of a source line form the header together.
func appendLines(dst []byte, lines []string, header string) []byte {
	for _, line := range lines {
		if !strings.HasPrefix(line, header) {
			dst = append(dst, line...)
			dst = append(dst, '\n')
		}
	}
	return dst
}

// editChangedLines returns the removed and added lines of edit in original,
// computed only over the lines the edit touches. Lines before the line
// holding edit.start and after the line holding edit.end are byte-identical
// in the materialized file, so whole-file diffing (changedLines over
// materialize(original)) trims those lines; restricting both sides to the
// affected lines (including the terminating newline, so an empty affected
// line is preserved as one empty line) yields the same sequences without
// copying or splitting the whole file per edit. When one side's lines are a
// prefix of the other's, prefix trimming in the whole-file diff can cross
// the region boundary, so those edits fall back to the whole-file diff.
func editChangedLines(original []byte, edit mutationEdit) (removed, added []string) {
	if edit.slot != 0 && edit.layout.unchanged {
		// The printer preserved the entire block outside this one line.
		start := edit.start + edit.span.start
		end := edit.start + edit.span.end
		indent := original[bytes.LastIndexByte(original[:start], '\n')+1 : start]
		before := string(original[start-len(indent) : end])
		after := string(indent) + string(edit.replacement)
		if before == after {
			return nil, nil
		}
		return []string{before}, []string{after}
	}
	lineStart := bytes.LastIndexByte(original[:edit.start], '\n') + 1
	lineEnd := len(original)
	if rel := bytes.IndexByte(original[edit.end:], '\n'); rel >= 0 {
		lineEnd = edit.end + rel + 1
	}
	before := original[lineStart:lineEnd]
	after := edit.splice(original[lineStart:edit.start], original[edit.end:lineEnd])
	beforeLines, afterLines := trimLinePrefix(splitDiffLines(before), splitDiffLines(after))
	if len(beforeLines) == 0 || len(afterLines) == 0 {
		mutated := edit.splice(original[:edit.start], original[edit.end:])
		return changedLines(original, mutated)
	}
	return diffAfterPrefix(beforeLines, afterLines)
}

// Both walks use the same printed block at a given range. Only the
// changed span and its new text vary between edits of that block.
type editKey struct {
	start, end int
	span       byteRange
	text       string
}

func (e mutationEdit) key() editKey {
	return editKey{e.start, e.end, e.span, string(e.replacement)}
}

// changedLines returns removed and added line text.
// The sequences match the "-" and "+" body lines of diff -u. MutantID ignores
// headers and context, so only these sequences affect the stable ID.
func changedLines(original, mutated []byte) (removed, added []string) {
	return diffAfterPrefix(trimLinePrefix(splitDiffLines(original), splitDiffLines(mutated)))
}

func trimLinePrefix(before, after []string) ([]string, []string) {
	for len(before) > 0 && len(after) > 0 && before[0] == after[0] {
		before, after = before[1:], after[1:]
	}
	return before, after
}

func diffAfterPrefix(before, after []string) (removed, added []string) {
	for len(before) > 0 && len(after) > 0 && before[len(before)-1] == after[len(after)-1] {
		before, after = before[:len(before)-1], after[:len(after)-1]
	}
	if len(before) == 0 || len(after) == 0 || (len(before) == 1 && len(after) == 1) {
		return before, after
	}
	return walkLineDiff(before, after)
}

func splitDiffLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	text := string(data)
	parts := strings.Split(text, "\n")
	if strings.HasSuffix(text, "\n") {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// suffix[i] indexes the projection of lines[i:], omitting unshared lines.
func projectLines(lines []string, shared map[string]bool, otherLen int) (projected []string, suffix []int) {
	suffix = projectionOffsets(lines, shared, otherLen)
	n := suffix[len(lines)]
	if n == len(lines) {
		return lines, suffix
	}
	projected = make([]string, 0, n)
	for i, line := range lines {
		if suffix[i+1] != suffix[i] {
			projected = append(projected, line)
		}
	}
	return projected, suffix
}

// A run can match at most otherLen lines. Keep its last copies so every
// suffix still has all the matches available to it in the original run.
func projectionOffsets(lines []string, shared map[string]bool, otherLen int) []int {
	offsets := make([]int, len(lines)+1)
	end := 0
	for i, line := range lines {
		if len(lines) > otherLen && i == end {
			end++
			for end < len(lines) && lines[end] == line {
				end++
			}
		}
		offsets[i+1] = offsets[i]
		if end-i <= otherLen && shared[line] {
			offsets[i+1]++
		}
	}
	return offsets
}

// sharedLines marks lines present on both sides, or returns nil if disjoint.
func sharedLines(before, after []string) map[string]bool {
	if len(before) > len(after) {
		before, after = after, before
	}
	seen := make(map[string]bool, len(before))
	for _, line := range before {
		seen[line] = false
	}
	found := false
	for _, line := range after {
		if _, ok := seen[line]; ok {
			seen[line] = true
			found = true
		}
	}
	if !found {
		return nil
	}
	return seen
}

func walkLineDiff(before, after []string) (removed, added []string) {
	shared := sharedLines(before, after)
	if shared == nil {
		return before, after
	}
	left, row := projectLines(before, shared, len(after))
	right, col := projectLines(after, shared, len(before))
	length, canDelete := lineMatches(left, right, len(shared))
	removed = slices.Grow(removed, len(before)-length)
	added = slices.Grow(added, len(after)-length)

	// Walk the raw lines. Even an unmatched column can tie with a
	// deletion, and deleting first determines which duplicate survives.
	i, j, matched := 0, 0, 0
	for i < len(before) && j < len(after) {
		if before[i] == after[j] {
			matched++
			i++
			j++
			continue
		}
		if row[i] == row[i+1] || canDelete(row[i], col[j], matched) {
			removed = append(removed, before[i])
			i++
			continue
		}
		added = append(added, after[j])
		j++
	}
	removed = append(removed, before[i:]...)
	added = append(added, after[j:]...)
	return removed, added
}

// A deletion wins ties exactly when dropping left[i] preserves the
// suffix LCS length. The walk has already consumed matched equal pairs.
type deletionTest func(i, j, matched int) bool

func lineMatches(left, right []string, distinct int) (int, deletionTest) {
	// Try the cost of a binary search per line before indexing pairs.
	passes := bits.Len(uint(min(len(left), len(right))))
	if length, test := nearMatches(left, right, passes); test != nil {
		return length, test
	}
	return reorderedMatches(left, right, distinct)
}

func nearMatches(left, right []string, passes int) (int, deletionTest) {
	a, b := left, right
	if len(a) > len(b) {
		a, b = b, a
	}
	// Dropping t trailing lines from both inputs loses at most t ordered
	// matches. A prefix that already needs too many skips rules out the
	// full search. Probe at least two lines per pass on the shorter side.
	trim := min(len(b)-len(b)/passes, len(a)-2*passes)
	if trim > 0 && matchStarts(a[:len(a)-trim], b[:len(b)-trim], passes) == nil {
		return 0, nil
	}
	starts := matchStarts(a, b, passes)
	if starts == nil {
		return 0, nil
	}
	length := len(a) - (len(starts) - 1)
	return length, func(i, j, matched int) bool {
		i++
		if len(left) > len(right) {
			i, j = j, i
		}
		skips := len(a) - i - (length - matched)
		return skips >= 0 && starts[skips][i] >= j
	}
}

// Each pass allows one more omission from a. Keep the rows for traceback.
func matchStarts(a, b []string, passes int) [][]int {
	starts := make([][]int, 0, passes)
	var row []int
	for range passes {
		row = latestStarts(a, b, row)
		starts = append(starts, row)
		if row[0] >= 0 {
			return starts
		}
	}
	return nil
}

// row[i] is the latest start in b that can match a[i:] with the allowed
// skips, or -1 if none. Either skip a[i] using the previous pass or match
// it before the start for a[i+1:]. The search only moves left in b, so
// each pass takes linear time even when lines repeat.
func latestStarts(a, b []string, previous []int) []int {
	row := make([]int, len(a)+1)
	row[len(a)] = len(b)
	for i := len(a) - 1; i >= 0; i-- {
		start := -1
		if previous != nil {
			start = previous[i+1]
		}
		for j := row[i+1] - 1; j > start; j-- {
			if a[i] == b[j] {
				start = j
				break
			}
		}
		row[i] = start
	}
	return row
}
