package engine

import "hash"

// Every original line that can match the printer already matches in place.
// Replacing one printed statement can therefore lose at most one match,
// but duplicates can move the surviving matches to different positions.
type repeatedBlock struct {
	before, after  []string
	shared         []bool
	latest         []int
	removed, added []byte
}

func newRepeatedBlock(before, after []string) *repeatedBlock {
	printed := linePositions(after)
	shared := make([]bool, len(before))
	for i, line := range before {
		_, shared[i] = printed[line]
		if shared[i] && line != after[i] {
			return nil
		}
	}
	return &repeatedBlock{before: before, after: after, shared: shared, latest: make([]int, len(before))}
}

func (b *repeatedBlock) write(h hash.Hash, pos int, text string) {
	old := b.after[pos]
	b.after[pos] = text
	lo, hi := 0, len(b.before)
	for lo < pos && b.shared[lo] {
		lo++
	}
	for hi > pos+1 && b.shared[hi-1] {
		hi--
	}
	b.trace(lo, hi, b.shared[pos] && !b.fit(lo, hi))
	b.after[pos] = old
	h.Write(b.removed)
	h.Write([]byte{0})
	h.Write(b.added)
}

// latest[i] is the last column where the suffix after i still fits.
func (b *repeatedBlock) fit(lo, hi int) bool {
	j := hi
	for i := hi - 1; i >= lo; i-- {
		if !b.shared[i] {
			continue
		}
		b.latest[i] = j
		j--
		for j >= lo && b.before[i] != b.after[j] {
			j--
		}
	}
	return j >= lo
}

func (b *repeatedBlock) trace(lo, hi int, skip bool) {
	b.removed, b.added = b.removed[:0], b.added[:0]
	j := lo
	for i := lo; i < hi; i++ {
		line := b.before[i]
		if !b.shared[i] {
			b.removed = append(append(b.removed, line...), '\n')
			continue
		}
		if skip && j <= b.latest[i] && (j == hi || line != b.after[j]) {
			skip = false
			b.removed = append(append(b.removed, line...), '\n')
			continue
		}
		for line != b.after[j] {
			b.added = append(append(b.added, b.after[j]...), '\n')
			j++
		}
		j++
	}
	for _, line := range b.after[j:hi] {
		b.added = append(append(b.added, line...), '\n')
	}
}
