//tealgo:app
package treasury

import "tealgo.dev/x/exp/rewards"

const places = 3

//tealgo:create
func Create() { pot = 0 }

//tealgo:readonly
func Power2(balance, target uint64) uint64 { return rewards.Power2(balance, target) }

//tealgo:readonly
func Power4(balance, target uint64) uint64 { return rewards.Power4(balance, target) }

//tealgo:readonly
func Power8(balance, target uint64) uint64 { return rewards.Power8(balance, target) }

//tealgo:readonly
func Power16(balance, target uint64) uint64 { return rewards.Power16(balance, target) }

//tealgo:readonly
func Power22(balance, target uint64) uint64 { return rewards.Power22(balance, target) }

//tealgo:readonly
func Power32(balance, target uint64) uint64 { return rewards.Power32(balance, target) }

//tealgo:readonly
func Blend(budget, weight, members, contribution, total uint64) uint64 {
	return rewards.Blend(budget, weight, members, contribution, total)
}

//tealgo:readonly
func Share(balance, target, budget, members, contribution, total uint64) uint64 {
	return rewards.Share(balance, target, budget, members, contribution, total)
}

//tealgo:clear
func Clear() bool { return true }

var roster = Global[bytes]("roster")
var pot = Global[uint64]("pot")
var frozenWeight = Global[uint64]("weight")
var prefixes = Global[bytes]("prefixes")
var claimed = Global[uint64]("claimed")
var remaining = Global[uint64]("remaining")

//tealgo:method
func Snapshot(a, b, c address, balance, target, budget, p, q, r uint64) {
	Assert(txn.Sender == app.Creator && pot == 0 && budget > 0 && budget <= balance, "invalid budget")
	Assert(a != Zero() && b != Zero() && c != Zero() && a != b && a != c && b != c, "invalid roster")
	roster = Encode(a) + Encode(b) + Encode(c)
	frozenWeight = rewards.Power22(balance, target)
	prefixes = Itob(0) + Itob(p) + Itob(p+q) + Itob(p+q+r)
	pot = budget
	remaining = budget
	claimed = 0
}

//tealgo:method
func Collect(slot uint64) uint64 {
	Assert(pot > 0, "no snapshot")
	Assert(slot < places && Extract(roster, slot*32, 32) == Encode(txn.Sender), "wrong sender")
	bit := 1 << slot
	Assert(claimed&bit == 0, "already paid")
	before := ExtractUint64(prefixes, 8*slot)
	points := ExtractUint64(prefixes, 8*slot+8) - before
	amount := rewards.Allocation(pot, frozenWeight, places, slot, before, points, ExtractUint64(prefixes, 8*places))
	Assert(amount <= remaining, "exhausted")
	remaining -= amount
	claimed |= bit
	return amount
}
