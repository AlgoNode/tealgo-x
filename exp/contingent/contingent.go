// Package contingent tracks up to 64 distinct offers. The caller authenticates
// each indexed owner, locks assets and enforces the deadline and transfers.
//
//tealgo:package
package contingent

// FailureReserve covers a failed acquisition one acceptance short of success.
func FailureReserve(threshold, bonus uint64) uint64 {
	Assert(threshold > 0 && threshold <= 64, "invalid threshold")
	return (threshold - 1) * bonus
}

// Reserve covers either outcome with a single prefunded balance.
func Reserve(threshold, price, bonus uint64) uint64 {
	failure := FailureReserve(threshold, bonus)
	return max(failure, threshold*price)
}

// Count the bits in each pair, nibble and byte. Multiplication folds the byte
// counts into the high byte. Only this multiplication deliberately wraps.
func count(mask uint64) uint64 {
	mask -= (mask >> 1) & 0x5555555555555555
	mask = (mask & 0x3333333333333333) + ((mask >> 2) & 0x3333333333333333)
	mask = (mask + (mask >> 4)) & 0x0f0f0f0f0f0f0f0f
	return MulWrap(mask, 0x0101010101010101) >> 56
}

// Succeeded checks a roster of owners numbered from zero and a capped book.
func Succeeded(accepted, owners, threshold uint64) bool {
	Assert(threshold > 0 && threshold <= owners && owners <= 64, "invalid roster")
	Assert(owners == 64 || accepted>>owners == 0, "ineligible acceptance")
	n := count(accepted)
	Assert(n <= threshold, "too many acceptances")
	return n == threshold
}

// Accept adds one eligible owner. Stop taking acceptances at the threshold.
func Accept(accepted, owners, threshold, owner uint64) uint64 {
	Assert(!Succeeded(accepted, owners, threshold), "book full")
	Assert(owner < owners, "ineligible owner")
	bit := 1 << owner
	Assert(accepted&bit == 0, "duplicate acceptance")
	return accepted | bit
}

// Claim consumes a single claim on a closed book. Closed says that no acceptance
// can follow, for good. In an open book a bonus could be paid before the offer
// succeeds, and then Reserve does not cover the payouts. Persist the returned mask
// with the payment and transfer or return of the owner's asset.
func Claim(closed bool, accepted, claimed, owners, threshold, owner, price, bonus uint64) (uint64, uint64) {
	Assert(closed, "book open")
	success := Succeeded(accepted, owners, threshold)
	Assert(owner < owners && claimed&accepted == claimed, "invalid claim")
	bit := 1 << owner
	Assert(accepted&bit != 0 && claimed&bit == 0, "absent or paid")
	if success {
		return claimed | bit, price
	}
	return claimed | bit, bonus
}

// Terms requires a sale to beat retaining the asset and taking the
// bonus for every owner within the declared valuation ceiling.
func Terms(price, bonus, ceiling uint64) bool {
	return price > bonus && ceiling < price-bonus
}
