package engine

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestUnequalRuns(t *testing.T) {
	r := rand.New(rand.NewPCG(343, 347))
	for range 16000 {
		var a, b strings.Builder
		for _, p := range []*strings.Builder{&a, &b} {
			maxRun := 3
			if p == &a {
				maxRun = 70
			}
			for n := r.IntN(8) + 1; n > 0; n-- {
				p.WriteString(strings.Repeat(string("ababcX"[r.IntN(6)])+"\n", r.IntN(maxRun)+1))
			}
		}
		for _, s := range [][2]string{{a.String(), b.String()}, {b.String(), a.String()}} {
			x, y := legacyChangedLines(s[0], s[1])
			v, w := changedLines([]byte(s[0]), []byte(s[1]))
			if !slices.Equal(x, v) || !slices.Equal(y, w) {
				t.Fatalf("mismatch: %q", s)
			}
		}
	}
}
