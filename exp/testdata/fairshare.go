// One immutable three-donor campaign. Use only on a private ledger.
//
//tealgo:app
package campaign

import "tealgo.dev/x/exp/fairshare"

const (
	unit   uint64 = 100_000
	places        = 3
	all           = 1<<places - 1 // a bit for each donor
)

var donors = Global[bytes]("donors")
var projects = Global[bytes]("projects")
var plan = Global[bytes]("plan")
var digest = Global[bytes]("digest")
var cutoff = Global[uint64]("cutoff")
var end = Global[uint64]("end")
var funded = Global[uint64]("funded")
var settled = Global[uint64]("settled")
var retired = Global[uint64]("retired")

//tealgo:create
func Create() {
	cleanCall()
	end = 0
}

//tealgo:readonly
func Check(proposal bytes) bool {
	cleanCall()
	return fairshare.Verify(proposal)
}

func cleanCall() {
	Assert(txn.RekeyTo == Zero(), "rekey")
}

func payment(to, closeTo, rekey address, paid, amount uint64) {
	cleanCall()
	Assert(global.GroupSize == 2 && txn.GroupIndex == 1, "payment group")
	Assert(to == app.Address && paid == amount, "payment")
	Assert(rekey == Zero() && closeTo == Zero(), "unsafe payment")
}

func roster(a, b, c address) bytes {
	Assert(a != Zero() && b != Zero() && c != Zero() && a != app.Address && b != app.Address && c != app.Address, "address")
	Assert(a != b && a != c && b != c, "duplicate")
	return Encode(a) + Encode(b) + Encode(c)
}

// A separate creator payment covers the application's minimum balance.
// The plan fixes even the choice between multiple optimal allocations.
//
//tealgo:method
func Open(seed pay, a, b, c, x, y, z address, proposal bytes, pledgeEnd, deadline uint64) bytes {
	Assert(txn.Sender == app.Creator && end == 0 && pledgeEnd > global.Round+4 && deadline <= global.Round+1_000_000, "opening")
	Assert(seed.Sender == txn.Sender, "reserve sender")
	payment(seed.Receiver, seed.CloseRemainderTo, seed.RekeyTo, seed.Amount, unit)
	Assert(a != x && a != y && a != z && b != x && b != y && b != z && c != x && c != y && c != z, "overlap")
	donors = roster(a, b, c)
	projects = roster(x, y, z)
	Assert(fairshare.Verify(proposal), "unfair")
	plan = proposal
	cutoff = pledgeEnd
	end = deadline
	funded = 0
	settled = 0
	retired = 0
	digest = fairshare.Snapshot(donors, projects, proposal, pledgeEnd, deadline)
	return digest
}

//tealgo:method
func Pledge(p pay, slot uint64, expected bytes) uint64 {
	Assert(p.Sender == txn.Sender, "direct donor")
	return credit(p.Sender, p.Receiver, p.CloseRemainderTo, p.RekeyTo, p.Amount, slot, expected)
}

// The donor authorizes the entire group through the first transaction.
// A separate fee-free caller gets no credit and no right to a refund.
//
//tealgo:method
func PledgeFor(p pay, slot uint64, expected bytes) uint64 {
	Assert(txn.Fee == 0 && p.Sender != txn.Sender, "relay")
	return credit(p.Sender, p.Receiver, p.CloseRemainderTo, p.RekeyTo, p.Amount, slot, expected)
}

func credit(payer, receiver, closeTo, rekey address, amount, slot uint64, expected bytes) uint64 {
	Assert(slot < places && global.Round < cutoff && digest == expected, "campaign")
	bit := 1 << slot
	Assert(funded&bit == 0 && Extract(donors, slot*32, 32) == Encode(payer), "donor")
	payment(receiver, closeTo, rekey, amount, unit*ExtractUint64(plan, slot*8))
	funded |= bit
	return funded
}

func send(to address, units uint64) {
	if units > 0 {
		itxn.Submit(itxn.Payment{Receiver: to, Amount: unit * units, Fee: 0})
	}
}

//tealgo:method
func Settle(expected bytes) {
	cleanCall()
	Assert(global.Round < end && funded == all && settled == 0 && expected == digest, "unavailable")
	book := plan
	Assert(fairshare.Verify(book), "unfair")
	settled = 1
	send(AsAddress(projects[:32]), ExtractUint64(book, 24))
	send(AsAddress(projects[32:64]), ExtractUint64(book, 32))
	send(AsAddress(projects[64:96]), ExtractUint64(book, 40))
}

// Anyone can trigger a refund, always to its original payer.
//
//tealgo:method
func Refund(slot uint64) {
	cleanCall()
	Assert(end > 0 && global.Round >= end && settled == 0 && slot < places, "unavailable")
	bit := 1 << slot
	Assert(funded&bit != 0, "unpaid")
	funded -= bit
	send(AsAddress(Extract(donors, slot*32, 32)), ExtractUint64(plan, slot*8))
}

func closeBalance() {
	itxn.Submit(itxn.Payment{Receiver: app.Creator, Amount: 0, CloseRemainderTo: app.Creator, Fee: 0})
}

// After discharge, anyone may return a later deposit to the same creator.
//
//tealgo:method
func Retire() {
	cleanCall()
	Assert(end > 0 && (settled == 1 || (global.Round >= end && funded == 0)), "outstanding")
	Assert(Balance(app.Address) > 0, "empty")
	retired = 1
	closeBalance()
}

// Only the creator can release the schema minimum. Close any outstanding
// surplus in this transaction so a last-minute deposit cannot block deletion.
//
//tealgo:method call DeleteApplication
func Destroy() {
	cleanCall()
	Assert(txn.Sender == app.Creator, "creator")
	if end != 0 { // one byte smaller than both in one condition
		Assert(retired == 1, "retire first")
	}
	if Balance(app.Address) > 0 {
		closeBalance()
	}
}

//tealgo:clear
func Clear() bool { return true }
