// Package acquisition records owner decisions without asset custody. Its account
// holds only the minimum balance of the boxes, which returns to the creator.
//
//tealgo:app
package acquisition

import "tealgo.dev/x/exp/contingent"

var owners = Global[uint64]("owners")
var threshold = Global[uint64]("threshold")
var price = Global[uint64]("price")
var bonus = Global[uint64]("bonus")
var accepted = Global[uint64]("accepted")
var claimed = Global[uint64]("claimed")
var closed = Global[uint64]("closed")
var registered = Global[uint64]("registered")
var valueLimit = Global[uint64]("ceiling")
var start = Global[uint64]("start")
var deadline = Global[uint64]("deadline")
var reserveLeft = Global[uint64]("reserve")
var positions = BoxMap[address, uint64]("o")

// The roster is complete this many rounds before the first acceptance, and owners
// can accept for at least as many. A real offer needs days.
const notice uint64 = 10

// Create fixes all rounds, before there is an owner. Owners accept from the round
// opening on, for the given number of rounds.
//
//tealgo:create
func Create(size, needed, purchase, refund, ceiling, opening, rounds uint64) {
	Assert(needed > 0 && needed <= size && size <= 64, "invalid roster")
	Assert(rounds >= notice && contingent.Terms(purchase, refund, ceiling), "unsafe terms")
	start = opening
	deadline = opening + rounds
	Assert(deadline <= global.Round+10_000_000, "too late")
	reserveLeft = contingent.Reserve(needed, purchase, refund)
	registered = 0
	valueLimit = ceiling
	owners = size
	threshold = needed
	price = purchase
	bonus = refund
	accepted = 0
	claimed = 0
	closed = 0
}

//tealgo:readonly
func FailureReserve(needed, refund uint64) uint64 {
	return contingent.FailureReserve(needed, refund)
}

//tealgo:readonly
func Reserve(needed, purchase, refund uint64) uint64 {
	return contingent.Reserve(needed, purchase, refund)
}

//tealgo:method
func EnrollOwner(who address) uint64 {
	Assert(txn.Sender == app.Creator && registered < owners && who != Zero(), "roster closed")
	Assert(global.Round+notice <= start, "too late")
	Assert(!positions.Exists(who), "duplicate owner")
	slot := registered
	positions[who] = slot
	registered++
	return slot
}

func checkOwner(owner uint64) {
	id, ok := positions[txn.Sender]
	Assert(ok && owner == id, "wrong owner")
}

// Accept needs the complete roster, so that every owner could read it before.
//
//tealgo:method
func Accept(owner uint64) uint64 {
	Assert(closed == 0 && registered == owners && global.Round >= start && global.Round < deadline, "book unavailable")
	checkOwner(owner)
	accepted = contingent.Accept(accepted, owners, threshold, owner)
	return accepted
}

//tealgo:method
func Finalize() bool {
	Assert(closed == 0, "book unavailable")
	success := contingent.Succeeded(accepted, owners, threshold)
	Assert(success || global.Round >= deadline, "too early")
	closed = 1
	return success
}

//tealgo:method
func Claim(owner uint64) uint64 {
	checkOwner(owner)
	next, amount := contingent.Claim(closed == 1, accepted, claimed, owners, threshold, owner, price, bonus)
	reserveLeft -= amount
	claimed = next
	return amount
}

// Release deletes the box of an owner who has nothing to claim. Anyone may call it.
//
//tealgo:method
func Release(who address) {
	Assert(closed == 1, "book open")
	id, ok := positions[who]
	Assert(ok, "no owner")
	bit := 1 << id
	Assert(accepted&bit == claimed&bit, "unclaimed")
	delete(positions, who)
	registered--
}

// Destroy returns the balance of the account to the creator, who also gets the
// minimum balance of the application back. No box can be left.
//
//tealgo:method call DeleteApplication
func Destroy() {
	Assert(txn.Sender == app.Creator, "creator")
	Assert(registered == 0, "boxes left")
	if Balance(app.Address) > 0 {
		itxn.Submit(itxn.Payment{Receiver: app.Creator, Amount: 0, CloseRemainderTo: app.Creator, Fee: 0})
	}
}

//tealgo:clear
func Clear() bool { return true }
