//tealgo:app
package clearing

import "tealgo.dev/x/exp/netting"

const (
	owners = 3
	all    = 1<<owners - 1 // a bit for each of them
)

//tealgo:create
func Create() { revision = 0 }

//tealgo:readonly
func Triangle(ab, bc, ca uint64) uint64 {
	return netting.Cycle3(ab, bc, ca)
}

//tealgo:readonly
func Square(ab, bc, cd, da uint64) uint64 {
	return netting.Cycle4(ab, bc, cd, da)
}

//tealgo:readonly
func Octagon(ab, bc, cd, de, ef, fg, gh, ha uint64) uint64 {
	return netting.Cycle8(ab, bc, cd, de, ef, fg, gh, ha)
}

//tealgo:readonly
func Settle(parties, debts bytes) bytes { return netting.Settle(parties, debts) }

//tealgo:readonly
func Verify(parties, debts, residuals bytes) bool {
	return netting.Verify(parties, debts, residuals)
}

//tealgo:clear
func Clear() bool { return true }

var roster = Global[bytes]("roster")
var revision = Global[uint64]("revision")
var approvals = Global[uint64]("approvals")
var first = Global[uint64]("ab")
var second = Global[uint64]("bc")
var third = Global[uint64]("ca")

// The app ID identifies one debt book and denomination.
//
//tealgo:method
func Bind(a, b, c address, id, ab, bc, ca uint64) {
	Assert(txn.Sender == app.Creator && revision == 0 && id > 0, "invalid revision")
	Assert(ab > 0 && bc > 0 && ca > 0, "empty debt")
	Assert(a != Zero() && b != Zero() && c != Zero() && a != b && a != c && b != c, "invalid roster")
	roster = Encode(a) + Encode(b) + Encode(c)
	revision = id
	approvals = 0
	first = ab
	second = bc
	third = ca
}

// The last consent applies all three debits atomically.
//
//tealgo:method
func Consent(slot, id, ab, bc, ca uint64) uint64 {
	Assert(revision > 0 && id == revision && ab == first && bc == second && ca == third, "wrong debts")
	Assert(slot < owners && Extract(roster, slot*32, 32) == Encode(txn.Sender), "wrong sender")
	bit := 1 << slot
	Assert(approvals&bit == 0, "duplicate consent")
	approvals |= bit
	if approvals != all {
		return 0
	}
	offset := netting.Cycle3(ab, bc, ca)
	first = ab - offset
	second = bc - offset
	third = ca - offset
	return offset
}
