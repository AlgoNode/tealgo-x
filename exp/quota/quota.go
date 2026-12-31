// Package quota checks equal-cost approval challenges. The application binds
// eligible voters, ballots and both sets of projects to one election snapshot.
//
//tealgo:package
package quota

// Droop checks strict affordability. MulDiv computes the full product before
// division, including for electorates that occupy all 64 bits.
func Droop(supporters, voters, seats, size uint64) bool {
	return voters > 0 && supporters <= voters && seats > 0 && seats <= 64 &&
		size > 0 && size <= seats && supporters > MulDiv(voters, size, seats+1)
}

// Count adjacent bits in pairs, nibbles and bytes. Each lane holds at most
// eight after the byte step, so the subsequent sums cannot carry across lanes.
func count(x uint64) uint64 {
	x -= (x >> 1) & 0x5555555555555555
	x = (x & 0x3333333333333333) + ((x >> 2) & 0x3333333333333333)
	x = (x + (x >> 4)) & 0x0f0f0f0f0f0f0f0f
	x += x >> 8
	x += x >> 16
	x += x >> 32
	return x & 127
}

// Supports compares the same voter's approval counts, excluding ties.
func Supports(ballot, winners, proposal uint64) bool {
	return count(ballot&proposal) > count(ballot&winners)
}

// AddSupport records one eligible strict improvement in a voter mask.
func AddSupport(seen, eligible, voter, ballot, winners, proposal uint64) uint64 {
	Assert(voter < 64, "invalid voter")
	bit := 1 << voter
	Assert(seen&eligible == seen && eligible&bit != 0, "ineligible voter")
	Assert(seen&bit == 0, "duplicate voter")
	Assert(Supports(ballot, winners, proposal), "no improvement")
	return seen | bit
}

// Blocks checks trusted support against the whole electorate. Winners must
// already fill all seats. Each bit in the project masks costs one seat.
func Blocks(seen, eligible, winners, proposal uint64) bool {
	return proposal&winners != proposal && seen&eligible == seen && Droop(count(seen), count(eligible), count(winners), count(proposal))
}
