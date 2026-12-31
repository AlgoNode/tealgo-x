// The package rewards with raw arguments, for each exported function. The examples
// check some inputs before the package does. Only for tests.
//
//tealgo:app
package checks

import "tealgo.dev/x/exp/rewards"

//tealgo:create
func Create() {}

//tealgo:method
func Power2(balance, target uint64) uint64 { return rewards.Power2(balance, target) }

//tealgo:method
func Power4(balance, target uint64) uint64 { return rewards.Power4(balance, target) }

//tealgo:method
func Power8(balance, target uint64) uint64 { return rewards.Power8(balance, target) }

//tealgo:method
func Power16(balance, target uint64) uint64 { return rewards.Power16(balance, target) }

//tealgo:method
func Power22(balance, target uint64) uint64 { return rewards.Power22(balance, target) }

//tealgo:method
func Power32(balance, target uint64) uint64 { return rewards.Power32(balance, target) }

//tealgo:method
func Blend(budget, weight, members, contribution, total uint64) uint64 {
	return rewards.Blend(budget, weight, members, contribution, total)
}

//tealgo:method
func Share(balance, target, budget, members, contribution, total uint64) uint64 {
	return rewards.Share(balance, target, budget, members, contribution, total)
}

//tealgo:method
func Allocation(budget, weight, members, index, before, points, total uint64) uint64 {
	return rewards.Allocation(budget, weight, members, index, before, points, total)
}

//tealgo:clear
func Clear() bool { return true }
