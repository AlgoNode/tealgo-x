// Package rewards computes integer shares from a fixed treasury snapshot.
// It does not authenticate contributions, record claims or move assets.
//
//tealgo:package
package rewards

const Scale uint64 = 1_000_000_000

func fullness(balance, target uint64) uint64 {
	Assert(target > 0, "empty target")
	return MulDiv(min(balance, target), Scale, target)
}

func square(x uint64) uint64 { return MulDiv(x, x, Scale) }

// Power2 returns the squared fullness in billionths, capped at Scale.
func Power2(balance, target uint64) uint64 { return square(fullness(balance, target)) }

// Power4 returns the fourth power of fullness, flooring each square.
func Power4(balance, target uint64) uint64 { return square(Power2(balance, target)) }

// Power8 returns the eighth power of fullness, flooring each square.
func Power8(balance, target uint64) uint64 { return square(Power4(balance, target)) }

// Power16 returns the sixteenth power of fullness, flooring each square.
func Power16(balance, target uint64) uint64 { return square(Power8(balance, target)) }

// Power22 uses six floor products in the order 2, 4, 5, 10, 11, 22.
func Power22(balance, target uint64) uint64 {
	x := fullness(balance, target)
	x4 := square(square(x))
	x5 := MulDiv(x4, x, Scale)
	x11 := MulDiv(square(x5), x, Scale)
	return square(x11)
}

// Power32 returns the thirty-second power of fullness, flooring each square.
func Power32(balance, target uint64) uint64 { return square(Power16(balance, target)) }

// Blend divides one pot equally and the other by contribution. With no
// contributions the whole budget is divided equally. Remainders stay unspent.
func Blend(budget, weight, members, contribution, total uint64) uint64 {
	Assert(weight <= Scale && members > 0 && contribution <= total, "invalid snapshot")
	if total == 0 {
		return budget / members
	}
	equal := MulDiv(budget, weight, Scale)
	return equal/members + MulDiv(budget-equal, contribution, total)
}

// Share uses the Power22 weight for a single member.
func Share(balance, target, budget, members, contribution, total uint64) uint64 {
	return Blend(budget, Power22(balance, target), members, contribution, total)
}

// Allocation partitions both pots without dust. Before is the sum of points
// of earlier members in a fixed, authenticated order.
func Allocation(budget, weight, members, index, before, points, total uint64) uint64 {
	Assert(weight <= Scale && index < members && before <= total && points <= total-before, "invalid position")
	equal := budget
	if total > 0 {
		equal = MulDiv(budget, weight, Scale)
	}
	amount := equal / members
	if index < equal%members {
		amount++
	}
	if total == 0 {
		return amount
	}
	pool := budget - equal
	part := MulDiv(pool, before+points, total) - MulDiv(pool, before, total)
	return amount + part
}
