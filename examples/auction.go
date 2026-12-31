// Package auction sells one NFT to the highest bidder. Who is outbid fetches his
// money when he likes, so nobody can stop the auction with an account that cannot
// be paid. Every bid brings the balance for the box of its own debt and gets it
// back. A bid near the end moves the end.
//
//tealgo:app global=5,2
package auction

import (
	"tealgo.dev/x/claims"
	"tealgo/guard"
	"tealgo/ledger"
	"tealgo/send"
)

const (
	extension = 10 * ledger.Minute // that are left at least after a bid
	raise     = 20                 // a bid is higher than the last one by a part of 20

	// deposit comes with every bid, on top of it.
	deposit = claims.DebtBalance
	// reserve is what Setup needs: the account, the NFT and the boxes at the end.
	reserve = 200_000 + 2*claims.TotalBalance + 2*claims.DebtBalance
)

const (
	empty uint64 = iota
	running
	settled
)

var (
	item    = Global[uint64]("item")
	least   = Global[uint64]("least") // the lowest first bid
	until   = Global[uint64]("until")
	state   = Global[uint64]("state")
	highest = Global[uint64]("highest") // 0 without a bid
	seller  = Global[address]("seller")
	bidder  = Global[address]("bidder")
)

//tealgo:create
func Create(id, lowest, end uint64) {
	Assert(lowest > 0 && end > global.LatestTimestamp, "bad rules")
	item = id
	least = lowest
	until = end
	state = empty
	highest = 0
	seller = txn.Sender
	bidder = Zero()
}

// Setup refuses an NFT that somebody could freeze or take away in the auction.
//
//tealgo:method
func Setup(payment pay) {
	Assert(txn.Sender == seller, "only the seller")
	guard.Payment(payment, seller, app.Address, payment.Amount)
	Assert(payment.Amount >= reserve, "the boxes need more")
	freeze, _ := AssetParam(item, AssetFreeze)
	clawback, _ := AssetParam(item, AssetClawback)
	Assert(freeze == Zero() && clawback == Zero(), "somebody controls the asset")
	send.Asset(item, app.Address, 0, 0) // the same as asa.OptIn, with the code of the other transfers
}

// Start takes the NFT.
//
//tealgo:method
func Start(nft axfer) {
	Assert(state == empty, "started already")
	guard.AssetTransfer(nft, seller, app.Address, item, 1)
	state = running
}

func next() uint64 {
	if highest == 0 {
		return least
	}
	return highest + max(highest/raise, 1)
}

// Next is the lowest bid that counts. The payment is that and the deposit.
//
//tealgo:readonly
func Next() (uint64, uint64) { return next(), deposit }

// Bid takes the payment before this call.
//
//tealgo:method
func Bid(payment pay) {
	Assert(state == running, "not running")
	Assert(global.LatestTimestamp < until, "too late")
	guard.Payment(payment, txn.Sender, app.Address, payment.Amount)
	Assert(payment.Amount >= next()+deposit, "too low")
	if highest > 0 {
		claims.Owe(0, bidder, highest+deposit)
	}
	highest = payment.Amount - deposit
	bidder = txn.Sender
	until = max(until, global.LatestTimestamp+extension)
}

// Settle ends the auction. Anybody can call it. It sends nothing: the winner
// fetches the NFT and the seller the money, or the NFT if there was no bid.
//
//tealgo:method
//tealgo:allow open-change "only after the end, and the bids decide who is owed what"
func Settle() {
	Assert(state == running, "not running")
	Assert(global.LatestTimestamp >= until, "still open")
	state = settled
	if highest == 0 {
		claims.Owe(item, seller, 1)
		return
	}
	claims.Owe(item, bidder, 1)
	claims.Owe(0, seller, highest)
}

// Take sends what the caller is owed: Algos with 0, or the NFT with its ID. The
// winner gets his deposit back with the NFT.
//
//tealgo:method
func Take(id uint64) uint64 {
	amount := claims.Take(id, txn.Sender)
	if id == 0 {
		send.Payment(txn.Sender, amount, 0)
		return amount
	}
	send.Asset(id, txn.Sender, amount, 0)
	if txn.Sender == bidder {
		send.Payment(txn.Sender, deposit, 0)
	}
	return amount
}

// Delete returns the reserve to the seller once nobody is owed anything.
//
//tealgo:bare call DeleteApplication
func Delete() {
	Assert(txn.Sender == seller, "only the seller")
	Assert(state != running, "not settled")
	Assert(claims.Total(0) == 0 && claims.Total(item) == 0, "somebody is owed")
	if ledger.HoldsAsset(app.Address, item) {
		itxn.Submit(itxn.AssetTransfer{Asset: item, Receiver: seller, Amount: 0, AssetCloseTo: seller, Fee: 0})
	}
	itxn.Submit(itxn.Payment{Receiver: seller, Amount: 0, CloseRemainderTo: seller, Fee: 0})
}

//tealgo:clear
func Clear() bool { return true }
