// Package netting computes maximal offsets around a simple directed cycle.
// The caller authenticates the participants, obligations and authorization.
//
//tealgo:package
package netting

// Cycle3 returns the common offset for A to B to C to A.
func Cycle3(ab, bc, ca uint64) uint64 {
	return min(ab, bc, ca)
}

// Cycle4 returns the common offset for four consecutive obligations.
func Cycle4(ab, bc, cd, da uint64) uint64 {
	return min(ab, bc, cd, da)
}

// Cycle8 returns the common offset for eight consecutive obligations.
func Cycle8(ab, bc, cd, de, ef, fg, gh, ha uint64) uint64 {
	return min(Cycle4(ab, bc, cd, de), Cycle4(ef, fg, gh, ha))
}

// Settle returns the residual debt of each participant to the next, wrapping
// to the first. Each unique one-byte participant ID has one positive uint64
// debt encoded in big-endian order. No aggregate sums are needed.
func Settle(parties, debts bytes) bytes {
	n := len(parties)
	// Spell out the upper bound so the compiler can price both loops.
	Assert(n <= 8 && (n == 3 || n == 4 || n == 8), "cycle size")
	Assert(len(debts) == n*8, "debt count")
	seen := ZeroBytes(32)
	offset := ExtractUint64(debts, 0)
	for i := range n {
		id := uint64(parties[i])
		Assert(GetBit(seen, id) == 0, "repeated participant")
		seen = SetBit(seen, id, 1)
		offset = min(offset, ExtractUint64(debts, 8*i))
	}
	Assert(offset > 0, "empty obligation")
	out := ""
	for i := range n {
		out += Itob(ExtractUint64(debts, 8*i) - offset)
	}
	return out
}

// Verify compares every residual with the maximal settlement. Invalid input
// cycles trap just as in Settle.
func Verify(parties, debts, residuals bytes) bool {
	return Settle(parties, debts) == residuals
}
