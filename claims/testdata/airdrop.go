// Package airdrop gives an asset to a list of accounts. Only the root of a Merkle
// tree of the list is stored. Anybody can claim for an account of the list. If it
// has not opted in to the asset yet, the contract can owe it the amount instead,
// without an end. Whoever asks for that pays for the box.
//
// The owner pays for the pages of the list and one box with the total. What is
// left of the asset and of his Algos goes back to him after the time is over.
//
//tealgo:app global=3,3
package airdrop

import (
	"tealgo.dev/x/claims"
	"tealgo/access"
	"tealgo/asa"
	"tealgo/guard"
	"tealgo/ledger"
	"tealgo/send"
)

const list = 0 // the only one of this contract

var (
	given = Global[uint64]("asset")
	until = Global[uint64]("until")
	root  = Global[bytes]("root")
)

//tealgo:create
func Create(id uint64, top [32]byte, end uint64) {
	Assert(end > global.LatestTimestamp, "over before it begins")
	access.Start(txn.Sender)
	given = id
	root = Encode(top)
	until = end
}

//tealgo:method
func Setup() {
	access.OnlyOwner()
	asa.OptIn(given)
}

// Claim sends an amount of the list to its account, which must hold the asset.
//
//tealgo:method
func Claim(index uint64, who address, amount uint64, proof [][32]byte) {
	use(index, who, amount, proof)
	Assert(ledger.HoldsAsset(who, given), "opt in first, or claim for later")
	send.Asset(given, who, amount, 0)
}

// ClaimLater writes the amount down for the account. The payment is Deposit. The
// account gets that back when it takes the amount. So there is no call for an amount
// of 0, which makes no debt and no box.
//
//tealgo:method
func ClaimLater(index uint64, who address, amount uint64, proof [][32]byte, payment pay) {
	Assert(amount > 0, "there is nothing to claim")
	guard.Payment(payment, txn.Sender, app.Address, deposit(who))
	use(index, who, amount, proof)
	claims.Owe(given, who, amount)
}

func deposit(who address) uint64 {
	if claims.Owed(given, who) > 0 {
		return 0 // the box is there already
	}
	return claims.DebtBalance
}

//tealgo:readonly
func Deposit(who address) uint64 { return deposit(who) }

// use needs the hashes beside the way from the entry to the root. A leaf begins
// with 0 and a node with 1, so that none can stand for the other.
func use(index uint64, who address, amount uint64, proof [][32]byte) {
	Assert(global.LatestTimestamp < until, "too late")
	hash := Hash(sha512_256, "\x00"+Itob(index)+AddressBytes(who)+Itob(amount))
	at := index
	for _, beside := range proof {
		if at%2 == 0 {
			hash = Hash(sha512_256, "\x01"+hash+Encode(beside))
		} else {
			hash = Hash(sha512_256, "\x01"+Encode(beside)+hash)
		}
		at /= 2
	}
	Assert(hash == root, "not on the list")
	claims.Once(list, index)
}

// Take is for accounts that opted in after the claim. It has no end.
//
//tealgo:method
func Take() uint64 {
	amount := claims.Take(given, txn.Sender)
	send.Asset(given, txn.Sender, amount, 0)
	send.Payment(txn.Sender, claims.DebtBalance, 0)
	return amount
}

// Close gives the owner what nobody claimed and nobody is owed. It deletes some
// pages of the list from first on, for the Algos in their boxes. Each one needs a
// reference to its box, so a long list takes several calls.
//
//tealgo:method
func Close(first, pages uint64) uint64 {
	access.OnlyOwner()
	Assert(global.LatestTimestamp >= until, "still open")
	for page := range pages {
		claims.Forget(list, first+page)
	}
	amount := claims.Free(given)
	send.Asset(given, txn.Sender, amount, 0)
	send.Payment(txn.Sender, claims.Free(0), 0)
	return amount
}

//tealgo:clear
func Clear() bool { return true }
