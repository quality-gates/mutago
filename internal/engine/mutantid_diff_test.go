package engine

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func formatChangedLines(removed, added []string) string {
	var b strings.Builder
	for _, line := range removed {
		fmt.Fprintf(&b, "-%s\n", line)
	}
	for _, line := range added {
		fmt.Fprintf(&b, "+%s\n", line)
	}
	return b.String()
}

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

	both := func(before, after string) {
		t.Helper()
		check(before, after)
		check(after, before)
	}
	both(reorderedLines(1024, 1024))
	original := strings.Repeat("a\nb\nc\nd\n", 257)
	rotated := strings.Repeat("c\nd\na\nb\n", 257)
	both(original, rotated)
	both(original, rotated+"a\n")
	// A near rotation can lose more than log2(n) matches yet need
	// far fewer rows than a packed table. Exercise both directions.
	pattern := strings.Repeat("a\nb\n", 640)
	moved := strings.Repeat("z\n", 17)
	both(moved+pattern, pattern+moved)
	both(moved+pattern+"a\n", pattern+moved)
	x, y := strings.Repeat("x\n", 129), strings.Repeat("y\n", 192)
	both(x+y, y+x+"x\n")
	// Unequal runs can still be paired from their ends. Intervening
	// unmatched lines must not change the deletion-first tie break.
	z := strings.Repeat("z\n", 640)
	both(x+"removed\n"+x+y+z, z+"added\n"+y+x)
	both(x+y+z+x, y+x+z+"added\n")
	both(x+y, strings.Repeat("y\nx\n", 32))
	both(x+"removed\n"+x+y, "added\ny\nx\ny\nx\n")

	for _, tc := range []struct{ n, distinct int }{
		{63, 11}, {64, 11}, {65, 11}, {127, 11}, {128, 11}, {129, 11},
		{513, 11}, {1024, 800},
	} {
		var before, after strings.Builder
		for i := range tc.n {
			fmt.Fprintf(&before, "%d\n", i%tc.distinct)
			if i%7 == 0 {
				before.WriteString("removed\n")
			}
			// The stride is coprime to each size, so every shared line
			// stays in the projection at the word boundaries.
			fmt.Fprintf(&after, "%d\n", (37*i+5)%tc.n%tc.distinct)
			if i%13 == 0 {
				after.WriteString("added\n")
			}
		}
		both("left\n"+before.String()+"end", "right\n"+after.String()+"other")
	}
}

func reorderedLines(n, distinct int) (string, string) {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d\n", i%distinct)
	}
	before := strings.Join(lines, "")
	slices.Reverse(lines)
	return before, strings.Join(lines, "")
}

func BenchmarkChangedLinesNearReorder(b *testing.B) {
	for _, n := range []int{3200, 12800, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			left := []byte(strings.Repeat("a\nb\nc\nd\n", n/4))
			right := []byte(strings.Repeat("c\nd\na\nb\n", n/4))
			want := []string{"a", "b"}
			b.ReportAllocs()
			for b.Loop() {
				removed, added := changedLines(left, right)
				if !slices.Equal(removed, want) || !slices.Equal(added, want) {
					b.Fatal("expected deletion of a, b followed by insertion of a, b")
				}
			}
		})
	}
}

func TestProjectLinesKeepsEndsOfLongRuns(t *testing.T) {
	lines := strings.Fields("x x x x y x x x")
	projected, suffix := projectLines(lines, map[string]bool{"x": true}, 2)
	if !slices.Equal(projected, strings.Fields("x x x x")) || !slices.Equal(suffix, []int{0, 0, 0, 1, 2, 2, 2, 3, 4}) {
		t.Fatalf("projection %v, suffixes %v", projected, suffix)
	}
}

// The repeated lines fit a sparse history, but only the moved run is lost.
func BenchmarkSparseRotation(b *testing.B) {
	cycle, _ := reorderedLines(1250, 1250)
	pattern := strings.Repeat(cycle, 80)
	moved := strings.Repeat("z\n", 17)
	left, right := []byte(moved+pattern), []byte(pattern+moved)
	b.ReportAllocs()
	for b.Loop() {
		removed, added := changedLines(left, right)
		if !slices.Equal(removed, added) || strings.Join(removed, "\n")+"\n" != moved {
			b.Fatal("expected only the moved run")
		}
	}
}

func BenchmarkChangedLinesReorder(b *testing.B) {
	for _, n := range []int{1024, 2048, 3200, 4096, 12800} {
		run := func(name, before, after string) {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) {
				left, right := []byte(before), []byte(after)
				b.ReportAllocs()
				for b.Loop() {
					changedLines(left, right)
				}
			})
		}
		before, after := reorderedLines(n, n)
		run("unique", before, after)
		before, after = reorderedLines(n, 8)
		run("repeated", before, after)
		pattern := strings.Repeat("a\nb\n", n/2)
		moved := strings.Repeat("z\n", 17)
		run("moved", moved+pattern, pattern+moved)
		x, y := strings.Repeat("x\n", n/2), strings.Repeat("y\n", n/2)
		run("runs", x+y, y+x)
		mixed := strings.Repeat("    a\n\tb\n    c\n\td\n", n/4)
		printed := strings.Repeat("\ta\n\tb\n\tc\n\td\n", n/4)
		run("mixed", mixed, printed)
		run("mixed-one-skip", mixed, strings.Replace(printed, "\tb\n", "\td\n", 1))
	}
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
