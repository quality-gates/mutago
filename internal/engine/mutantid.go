package engine

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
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
func mutantIdentities(pkg *types.Package, info *types.Info, fset *token.FileSet, file ast.Node, original []byte, relFile, mutatorName string, m mutator.Mutator) map[string]string {
	ids := make(map[string]string)
	occurrences := make(map[string]int)
	item := mutatorItem{Name: mutatorName, Mutator: m}
	visitEdits(context.Background(), pkg, info, file, fset, original, item, func(change capturedMutation) {
		if change.err != nil {
			return // The filtered walk reports capture failures.
		}
		key := change.edit.key()
		if _, dup := ids[key]; !dup {
			text := formatChangedLines(editChangedLines(original, change.edit))
			ids[key] = baseline.MutantIDAt(relFile, mutatorName, text, occurrences[text])
			occurrences[text]++
		}
	})
	return ids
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
	lineStart := bytes.LastIndexByte(original[:edit.start], '\n') + 1
	lineEnd := len(original)
	if rel := bytes.IndexByte(original[edit.end:], '\n'); rel >= 0 {
		lineEnd = edit.end + rel + 1
	}
	before := original[lineStart:lineEnd]
	after := make([]byte, 0, lineEnd-lineStart-(edit.end-edit.start)+len(edit.replacement))
	after = append(after, original[lineStart:edit.start]...)
	after = append(after, edit.replacement...)
	after = append(after, original[edit.end:lineEnd]...)
	beforeLines, afterLines := trimLinePrefix(splitDiffLines(before), splitDiffLines(after))
	if len(beforeLines) == 0 || len(afterLines) == 0 {
		mutated := make([]byte, 0, len(original)-(edit.end-edit.start)+len(edit.replacement))
		mutated = append(mutated, original[:edit.start]...)
		mutated = append(mutated, edit.replacement...)
		mutated = append(mutated, original[edit.end:]...)
		return changedLines(original, mutated)
	}
	return diffAfterPrefix(beforeLines, afterLines)
}

// key identifies one edit within one file.
func (e mutationEdit) key() string {
	return fmt.Sprintf("%d:%d:%s", e.start, e.end, e.replacement)
}

func formatChangedLines(removed, added []string) string {
	var b strings.Builder
	b.Grow(diffLineBytes(removed) + diffLineBytes(added))
	writeDiffLines(&b, "-", removed)
	writeDiffLines(&b, "+", added)
	return b.String()
}

func diffLineBytes(lines []string) int {
	n := 2 * len(lines) // prefix and newline
	for _, line := range lines {
		n += len(line)
	}
	return n
}

func writeDiffLines(b *strings.Builder, prefix string, lines []string) {
	for _, line := range lines {
		b.WriteString(prefix)
		b.WriteString(line)
		b.WriteByte('\n')
	}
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

// Lines absent from the other side cannot contribute to any suffix LCS.
// suffix[i] indexes the projection of lines[i:], including the empty suffix.
func projectLines(lines []string, shared map[string]bool) (projected []string, suffix []int) {
	suffix = make([]int, len(lines)+1)
	for i, line := range lines {
		if shared[line] {
			projected = append(projected, line)
		}
		suffix[i+1] = len(projected)
	}
	return projected, suffix
}

// sharedLines marks lines present on both sides, or returns nil if disjoint.
func sharedLines(before, after []string) map[string]bool {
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
	left, row := projectLines(before, shared)
	right, col := projectLines(after, shared)
	remaining, canKeep := lineMatches(left, right)

	// Walk the raw lines. Even an unmatched column can tie with a
	// deletion, and deleting first determines which duplicate survives.
	i, j := 0, 0
	for i < len(before) && j < len(after) {
		if before[i] == after[j] {
			remaining--
			i++
			j++
			continue
		}
		if canKeep(row[i+1], col[j], remaining) {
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

// lineMatches returns the longest common subsequence length and a test for
// whether the suffixes at i and j can still match keep lines. Each pass
// permits one more skip in the shorter projection. Stop at the first fit.
func lineMatches(left, right []string) (int, func(i, j, keep int) bool) {
	a, b := left, right
	if len(a) > len(b) {
		a, b = b, a
	}
	var starts [][]int
	var previous []int
	for {
		row := latestStarts(a, b, previous)
		starts = append(starts, row)
		if row[0] >= 0 {
			break
		}
		previous = row
	}
	return len(a) - (len(starts) - 1), func(i, j, keep int) bool {
		if len(left) > len(right) {
			i, j = j, i
		}
		skips := len(a) - i - keep
		return skips >= 0 && starts[skips][i] >= j
	}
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
