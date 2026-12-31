// Package reserves prices fee-free trades against a fraction of a pool.
// Keep the two total balances, two active balances and round together.
//
//tealgo:package
package reserves

// Active floors the selected fraction of a reserve, which may be zero.
func Active(total, num, den uint64) uint64 {
	Assert(num > 0 && num <= den, "invalid fraction")
	return MulDiv(total, num, den)
}

// Open starts a new round from the totals, or retains both post-trade
// active balances during the same round. Zero is the initial last round.
func Open(x, y, a, b, last, round, num, den uint64) (uint64, uint64) {
	Assert(round > 0 && last <= round, "invalid round")
	Assert(a <= x && b <= y, "active exceeds total")
	if last == round {
		Assert(num > 0 && num <= den, "invalid fraction")
		return a, b
	}
	return Active(x, num, den), Active(y, num, den)
}

// Quote gives the output for active balances a and b, rounded down. A positive
// input may be too small to buy one output unit.
//
// Open rounds down, so a and b lie less than one unit below num/den of the two
// totals. The curve through those exact shares leaves the passive rest in the same
// ratio, and then no trade on it, in either direction, takes the product of the
// totals below its value at the opening (the inequality of the means). With a+1 for
// a no output is above that curve, nor above the one through a and b.
func Quote(a, b, amount uint64) uint64 {
	Assert(a > 0 && b > 0 && amount > 0, "empty trade")
	return MulDiv(b, amount, a+1+amount)
}

// Swap returns updated totals, updated active balances and the output.
// Call Open first. Passive balances stay fixed during a trade. For a trade of y for
// x give both pairs the other way round.
func Swap(x, y, a, b, amount, least uint64) (uint64, uint64, uint64, uint64, uint64) {
	Assert(a <= x && b <= y, "active exceeds total")
	out := Quote(a, b, amount)
	Assert(out > 0 && out >= least, "slippage")
	return x + amount, y - out, a + amount, b - out, out
}
