// Package matching computes whole-lot fills for a pair of compatible orders.
// The application authenticates orders and applies both debits atomically.
//
//tealgo:package
package matching

import "tealgo/math"

// Greedy fills as many lots as possible immediately.
func Greedy(a, b uint64) uint64 { return min(a, b) }

// Fractional adapts the online rule in https://arxiv.org/abs/2608.23350.
// Both endpoints start with the same positive capacity. Round down once.
func Fractional(a, b, capacity uint64) uint64 {
	Assert(capacity > 0 && a <= capacity && b <= capacity, "invalid capacity")
	// floor((2*(a+b)-capacity)/4) = floor((a+b-ceil(capacity/2))/2).
	// Subtract the threshold before averaging to avoid a 65-bit sum.
	half := capacity/2 + capacity%2
	if a >= half {
		return min(Greedy(a, b), math.Average(a-half, b))
	}
	gap := half - a
	if b <= gap {
		return 0
	}
	return min(a, (b-gap)/2)
}

// Verify accepts a positive exact rounded fill. Invalid capacities return false.
func Verify(a, b, capacity, fill uint64) bool {
	return fill > 0 && capacity > 0 && a <= capacity && b <= capacity && Fractional(a, b, capacity) == fill
}

// Residual applies a feasible fill under either policy. Verify the policy separately.
func Residual(a, b, fill uint64) (uint64, uint64) {
	Assert(fill <= Greedy(a, b), "excess fill")
	return a - fill, b - fill
}
