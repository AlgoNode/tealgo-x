package exp

import (
	"math/big"
	"math/bits"
)

// RewardScale is the number of billionths in a full treasury.
const RewardScale uint64 = 1_000_000_000

// rewardFloor uses arbitrary precision. Callers ensure b <= divisor and divisor > 0.
func rewardFloor(a, b, divisor uint64) uint64 {
	n := new(big.Int).SetUint64(a)
	n.Mul(n, new(big.Int).SetUint64(b))
	return n.Quo(n, new(big.Int).SetUint64(divisor)).Uint64()
}

// RewardPower evaluates a supported exponent from its most significant bit.
// Rounding each product matches the contract even when a single floor of
// the exact rational power would give a different answer.
func RewardPower(balance, target, exponent uint64) (uint64, bool) {
	switch exponent {
	case 2, 4, 8, 16, 22, 32:
	default:
		return 0, false
	}
	if target == 0 {
		return 0, false
	}
	x := rewardFloor(RewardScale, min(balance, target), target)
	w := x
	for bit := bits.Len64(exponent) - 2; bit >= 0; bit-- {
		w = rewardFloor(w, w, RewardScale)
		if exponent&(1<<bit) != 0 {
			w = rewardFloor(w, x, RewardScale)
		}
	}
	return w, true
}

// RewardBlend computes one payout. Invalid weights or counts return false.
func RewardBlend(budget, weight, members, contribution, total uint64) (uint64, bool) {
	if weight > RewardScale || members == 0 || contribution > total {
		return 0, false
	}
	if total == 0 {
		return budget / members, true
	}
	equal := rewardFloor(budget, weight, RewardScale)
	return equal/members + rewardFloor(budget-equal, contribution, total), true
}

// RewardShare uses the exponent 22 and a fixed snapshot for a member.
func RewardShare(balance, target, budget, members, contribution, total uint64) (uint64, bool) {
	w, ok := RewardPower(balance, target, 22)
	if !ok {
		return 0, false
	}
	return RewardBlend(budget, w, members, contribution, total)
}

// RewardAllocation quotes a member's exact allocation in a fixed roster.
func RewardAllocation(budget, weight, members, index, before, points, total uint64) (uint64, bool) {
	if index >= members || weight > RewardScale || before > total || points > total-before {
		return 0, false
	}
	equal := budget
	if total != 0 {
		equal = rewardFloor(budget, weight, RewardScale)
	}
	amount := equal / members
	if index < equal%members {
		amount++
	}
	if total != 0 {
		pool := budget - equal
		amount += rewardFloor(pool, before+points, total) - rewardFloor(pool, before, total)
	}
	return amount, true
}
