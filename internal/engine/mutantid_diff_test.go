package engine

import (
	"slices"
	"strings"
	"testing"
)

func TestChangedLinesMatchesLegacy(t *testing.T) {
	check := func(before, after string) {
		t.Helper()
		wantRemoved, wantAdded := legacyChangedLines(before, after)
		removed, added := changedLines([]byte(before), []byte(after))
		if !slices.Equal(removed, wantRemoved) || !slices.Equal(added, wantAdded) {
			t.Fatalf("%q -> %q: removed %q, added %q; want removed %q, added %q",
				before, after, removed, added, wantRemoved, wantAdded)
		}
	}

	inputs := []string{""}
	start := 0
	for range 4 {
		level := inputs[start:]
		start = len(inputs)
		for _, prefix := range level {
			for _, line := range []string{"", "a", "b", "c"} {
				inputs = append(inputs, prefix+line+"\n")
			}
		}
	}
	for _, before := range inputs {
		for _, after := range inputs {
			check(before, after)
		}
	}

	// Skipping the unmatched x before considering deletion would match
	// the first a instead of the second and change the order of removals.
	check("a\nb\na\nc\n", "x\na\ny\n")
	check("a\nb\n", "b\na\n")
	check("x\na\nz\nb\nq\n", "y\na\nb\nr\n")
	check("x\na\na\nb\nq\n", "y\na\nb\nr\n")
	check("y\na\nb\nr\n", "x\na\na\nb\nq\n")
	for _, count := range []int{1, 5, 40} {
		mixed := strings.Repeat("    a\n\tb\n    c\n\ta\n    b\n\tc\n", count)
		printed := strings.Repeat("\ta\n\tb\n\tc\n", 2*count)
		edit := strings.Replace(printed, "\tb\n", "\t_ = x\n", 1)
		check(mixed, edit)
		check(edit, mixed)
	}
	left := strings.Repeat("    x++\n", 80)
	right := strings.Repeat("\tx++\n", 80)
	check("head\n"+left+"a\n\nb\n"+left+"tail", "head\n"+right+"b\n\na\n"+right+"tail")
}

// legacyChangedLines keeps the pre-projection suffix table and traceback
// independent of the production diff, including its trimming rules.
func legacyChangedLines(original, mutated string) (removed, added []string) {
	lines := func(text string) []string {
		if text == "" {
			return nil
		}
		return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
	before, after := lines(original), lines(mutated)
	for len(before) > 0 && len(after) > 0 && before[0] == after[0] {
		before, after = before[1:], after[1:]
	}
	n, m := len(before), len(after)
	for n > 0 && m > 0 && before[n-1] == after[m-1] {
		n--
		m--
	}

	dp := make([][]int, n+1)
	dp[n] = make([]int, m+1)
	for i := n - 1; i >= 0; i-- {
		dp[i] = make([]int, m+1)
		for j := m - 1; j >= 0; j-- {
			if before[i] == after[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case before[i] == after[j]:
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			removed = append(removed, before[i])
			i++
		default:
			added = append(added, after[j])
			j++
		}
	}
	return append(removed, before[i:n]...), append(added, after[j:m]...)
}
