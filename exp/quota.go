package exp

import "math/bits"

// QuotaDroop checks the strict Droop inequality using two 128-bit products.
func QuotaDroop(supporters, voters, seats, size uint64) bool {
	if voters == 0 || supporters > voters || seats == 0 || seats > 64 || size == 0 || size > seats {
		return false
	}
	lh, ll := bits.Mul64(supporters, seats+1)
	rh, rl := bits.Mul64(voters, size)
	return lh > rh || lh == rh && ll > rl
}

// QuotaSupports checks for a strict increase in approved projects.
func QuotaSupports(ballot, winners, proposal uint64) bool {
	return bits.OnesCount64(ballot&proposal) > bits.OnesCount64(ballot&winners)
}

// QuotaAddSupport validates a voter index, eligibility, uniqueness and ballot.
// Failure returns the original mask and false.
func QuotaAddSupport(seen, eligible, voter, ballot, winners, proposal uint64) (uint64, bool) {
	bit := uint64(1) << voter
	if voter >= 64 || seen&^eligible != 0 || eligible&bit == 0 || seen&bit != 0 ||
		!QuotaSupports(ballot, winners, proposal) {
		return seen, false
	}
	return seen | bit, true
}

// QuotaBlocks checks the masked tally for an equal-cost, fully filled election.
func QuotaBlocks(seen, eligible, winners, proposal uint64) bool {
	return proposal&winners != proposal && seen&^eligible == 0 && QuotaDroop(
		uint64(bits.OnesCount64(seen)), uint64(bits.OnesCount64(eligible)),
		uint64(bits.OnesCount64(winners)), uint64(bits.OnesCount64(proposal)))
}
