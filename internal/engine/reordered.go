package engine

import (
	"math/bits"
	"sort"
)

func reorderedMatches(left, right []string, distinct int) (int, deletionTest) {
	positions := make(map[string][]int, min(distinct, len(left)))
	first := make([]int, len(left))
	for i, line := range left {
		if indices := positions[line]; indices != nil {
			positions[line] = append(indices, i)
		} else {
			first[i] = i
			positions[line] = first[i : i+1 : i+1]
		}
	}
	// Compare a binary search per equal pair with one update per word.
	words := (len(left) + 63) / 64
	search := bits.Len(uint(min(len(left), len(right))))
	budget := int64(words) * int64(len(right)) / int64(search)
	pairs, count := sparsePairs(positions, right, budget)
	// A small rotation can have many equal pairs even in a sparse
	// table. Try linear rows while they cost less than searching those
	// pairs (or updating every packed word for a dense table).
	passes := min(len(left), len(right)) / 64
	if pairs != nil {
		passes = int(count * int64(search) / int64(max(len(left), len(right))))
	}
	if passes > search {
		if length, test := nearMatches(left, right, passes); test != nil {
			return length, test
		}
	}
	if pairs != nil {
		return sparseMatches(pairs)
	}
	return packedMatches(positions, right, len(left), words)
}

// A line confined to a single run on each side can always match from
// the ends of the runs. This preserves the optimum for every suffix pair
// without enumerating the Cartesian product of the two runs.
func sparsePairs(positions map[string][]int, right []string, budget int64) ([][]int, int64) {
	pairs := make([][]int, len(right))
	var count int64
	var ends map[string]int
	for j, line := range right {
		indices := positions[line]
		if len(indices) > 1 && indices[len(indices)-1]-indices[0]+1 == len(indices) {
			if ends == nil {
				ends = runEnds(right)
			}
			if end := ends[line]; end >= 0 {
				i := len(indices) - 1 - (end - j)
				if i < 0 {
					continue
				}
				indices = indices[i : i+1]
			}
		}
		pairs[j] = indices
		count += int64(len(indices))
		if count > budget {
			return nil, 0
		}
	}
	return pairs, count
}

func runEnds(lines []string) map[string]int {
	ends := make(map[string]int)
	for j, line := range lines {
		if last, found := ends[line]; found && last != j-1 {
			ends[line] = -1
		} else {
			ends[line] = j
		}
	}
	return ends
}

// Hunt-Szymanski on reversed suffixes. For length k+1, keep the history
// of the latest possible start in left as the right suffix grows.
func sparseMatches(pairs [][]int) (int, deletionTest) {
	type start struct{ i, j int }
	var history [][]start
	for j := len(pairs) - 1; j >= 0; j-- {
		// Increasing i prevents extending a match made at this same j.
		for _, i := range pairs[j] {
			k := sort.Search(len(history), func(k int) bool {
				h := history[k]
				return h[len(h)-1].i <= i
			})
			if k == len(history) {
				history = append(history, nil)
			}
			history[k] = append(history[k], start{i, j})
		}
	}
	return len(history), func(i, j, matched int) bool {
		if matched == len(history) {
			return true
		}
		// The walk never moves left, so expired starts stay expired.
		k := len(history) - matched - 1
		h := history[k]
		for h[len(h)-1].j < j {
			h = h[:len(h)-1]
		}
		history[k] = h
		return h[len(h)-1].i > i
	}
}

// Column j stores LCS(i,j) - LCS(i+1,j) in bit n-1-i. Low bits
// represent short suffixes, so subtraction propagates toward longer ones.
func packedMatches(positions map[string][]int, right []string, n, words int) (int, deletionTest) {
	masks := make(map[string][]uint64, len(positions))
	for line, indices := range positions {
		mask := make([]uint64, words)
		for _, i := range indices {
			bit := n - 1 - i
			mask[bit/64] |= 1 << (bit % 64)
		}
		masks[line] = mask
	}

	table := make([]uint64, (len(right)+1)*words)
	for j := len(right) - 1; j >= 0; j-- {
		col := table[j*words:]
		// Between consecutive increases in the previous column, the
		// first matching bit can move the next increase earlier.
		// Subtracting (prev << 1) | 1 selects the first set bit in
		// each such interval, including the previous increase itself.
		shift, borrow := uint64(1), uint64(0)
		for w, mask := range masks[right[j]] {
			prev := col[words+w]
			x := prev | mask
			diff, next := bits.Sub64(x, prev<<1|shift, borrow)
			col[w] = x &^ diff
			shift, borrow = prev>>63, next
		}
	}
	length := 0
	for _, word := range table[:words] {
		length += bits.OnesCount64(word)
	}
	return length, func(i, j, _ int) bool {
		bit := n - 1 - i
		return table[j*words+bit/64]&(1<<(bit%64)) == 0
	}
}
