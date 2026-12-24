package domain

// FinishedThrough reports whether dispatches 1 to n have all finished. It is
// false for n <= 0.
func (s RunState) FinishedThrough(n int) bool {
	if n <= 0 {
		return false
	}
	for seq := 1; seq <= n; seq++ {
		if !s.FinishedSeqs[seq] {
			return false
		}
	}
	return true
}

// applyFinished returns finished with seqs added. It never changes its input.
func applyFinished(finished map[int]bool, seqs []int) map[int]bool {
	if len(seqs) == 0 {
		return finished
	}
	out := make(map[int]bool, len(finished)+len(seqs))
	for seq, done := range finished {
		out[seq] = done
	}
	for _, seq := range seqs {
		out[seq] = true
	}
	return out
}
