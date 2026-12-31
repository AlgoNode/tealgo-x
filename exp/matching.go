package exp

import "math/big"

// MatchGreedy fills all immediately available lots.
func MatchGreedy(a, b uint64) uint64 { return min(a, b) }

// MatchFractional evaluates the fractional matching rule in whole lots.
// False indicates that capacity is zero or an endpoint exceeds it.
func MatchFractional(a, b, capacity uint64) (uint64, bool) {
	if capacity == 0 || a > capacity || b > capacity {
		return 0, false
	}
	// Evaluate the unscaled numerator directly, independent of the AVM path.
	x := new(big.Int).Add(new(big.Int).SetUint64(a), new(big.Int).SetUint64(b))
	x.Lsh(x, 1).Sub(x, new(big.Int).SetUint64(capacity))
	if x.Sign() <= 0 {
		return 0, true
	}
	return min(a, b, x.Rsh(x, 2).Uint64()), true
}

// MatchVerify accepts only a positive exact rounded fractional fill for valid inputs.
func MatchVerify(a, b, capacity, fill uint64) bool {
	want, ok := MatchFractional(a, b, capacity)
	return ok && fill > 0 && fill == want
}

// MatchResidual returns both remaining balances and whether the fill was feasible.
func MatchResidual(a, b, fill uint64) (uint64, uint64, bool) {
	if fill > min(a, b) {
		return 0, 0, false
	}
	return a - fill, b - fill, true
}
