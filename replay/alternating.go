package engine

import (
	"os"
	"strings"
	"testing"
)

func TestAlternating(t *testing.T) {
	a := strings.Fields(strings.Repeat("a b ", 250) + strings.Repeat("c d ", 250))
	b := strings.Fields(strings.Repeat("c d ", 250000) + strings.Repeat("a b ", 250000))
	cost(t, "alternating", 1, 0, func() {
		r, s := walkLineDiff(a, b)
		if len(r) != 500 || len(s) != len(b)-500 || strings.Join(r, "") != strings.Repeat("ab", 250) {
			t.Fatalf("%s: removed %d, added %d", os.Getenv("MODE"), len(r), len(s))
		}
	})
}
