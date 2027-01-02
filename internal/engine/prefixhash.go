package engine

import "hash"

// A block walk changes one statement at a time in source order. Feed
// the common bytes once and finish each suffix on a separate hash.
type prefixHash struct {
	state  hash.Cloner
	offset int
}

func (p *prefixHash) branch(prefix []byte) hash.Hash {
	p.state.Write(prefix[p.offset:])
	p.offset = len(prefix)
	h, err := p.state.Clone()
	if err != nil {
		panic(err) // MD5 supports Clone unconditionally.
	}
	return h
}
