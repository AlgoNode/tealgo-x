package exp

import "math/bits"

// ContingentFailureReserve quotes the largest possible failure payout.
func ContingentFailureReserve(threshold, bonus uint64) (uint64, bool) {
	if threshold == 0 || threshold > 64 {
		return 0, false
	}
	high, value := bits.Mul64(threshold-1, bonus)
	if high != 0 {
		return 0, false
	}
	return value, true
}

// ContingentReserve checks both aggregate payouts before accepting the terms.
func ContingentReserve(threshold, price, bonus uint64) (uint64, bool) {
	failure, ok := ContingentFailureReserve(threshold, bonus)
	high, purchase := bits.Mul64(threshold, price)
	if !ok || high != 0 {
		return 0, false
	}
	return max(purchase, failure), true
}

// ContingentSucceeded reports success and whether the recorded book is valid.
func ContingentSucceeded(accepted, owners, threshold uint64) (bool, bool) {
	n := uint64(bits.OnesCount64(accepted))
	valid := threshold > 0 && threshold <= owners && owners <= 64 && uint64(bits.Len64(accepted)) <= owners && n <= threshold
	return valid && n == threshold, valid
}

// ContingentAccept records an acceptance from an eligible index on an open book.
func ContingentAccept(accepted, owners, threshold, owner uint64) (uint64, bool) {
	next := accepted | (uint64(1) << owner)
	if _, ok := ContingentSucceeded(next, owners, threshold); !ok || next == accepted {
		return 0, false
	}
	return next, true
}

// ContingentClaim returns the updated claim mask, payout and validity flag. A book
// that is not closed for good has no valid claim.
func ContingentClaim(closed bool, accepted, claimed, owners, threshold, owner, price, bonus uint64) (uint64, uint64, bool) {
	success, ok := ContingentSucceeded(accepted, owners, threshold)
	unpaid := accepted &^ claimed
	bit := uint64(1) << owner
	if !closed || !ok || claimed&^accepted != 0 || unpaid&bit == 0 {
		return 0, 0, false
	}
	if success {
		return claimed | bit, price, true
	}
	return claimed | bit, bonus, true
}

// ContingentTerms requires a sale to beat retaining the asset and taking the
// bonus for every owner within the declared valuation ceiling.
func ContingentTerms(price, bonus, ceiling uint64) bool {
	return price > bonus && ceiling < price-bonus
}
