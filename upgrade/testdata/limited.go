// Package limited keeps Algos of its users with two packages together: all of them
// can take out only a fixed amount in a day, and the owner can replace the program
// after a week. While an update waits, neither the limit nor the pause holds.
// Otherwise the owner could keep everybody inside until it comes.
//
//tealgo:app global=4,3
package limited

import (
	"tealgo.dev/x/ratelimit"
	"tealgo.dev/x/upgrade"
	"tealgo/access"
	"tealgo/guard"
	"tealgo/ledger"
	"tealgo/send"
)

const (
	out        = "out" // the key of the only limit
	daily      = 1_000_000
	boxBalance = 2_500 + 400*(1+32+8)
)

var balances = BoxMap[address, uint64]("b")

// Create comes before anything else. After it somebody has to put in the minimum
// balance of the account and of the box of the limit, and leave it there. Otherwise
// the last users cannot take out all of their money.
//
//tealgo:create
func Create() {
	access.Start(txn.Sender)
	upgrade.Start(ledger.Week, ledger.Day)
}

// Deposit takes the balance for the box from the first payment.
//
//tealgo:method
func Deposit(payment pay) uint64 {
	guard.Payment(payment, txn.Sender, app.Address, payment.Amount)
	amount := payment.Amount
	if has, known := balances[txn.Sender]; known {
		amount += has
	} else {
		amount -= boxBalance
	}
	balances[txn.Sender] = amount
	return amount
}

// Withdraw returns the balance for the box with the last unit.
//
//tealgo:method
func Withdraw(amount uint64) {
	if !upgrade.Pending() { // everybody can leave before an update
		access.Running()
		ratelimit.Use(out, amount, daily, ledger.Day)
	}
	has := balances[txn.Sender]
	Assert(amount <= has, "more than there is")
	if amount == has {
		delete(balances, txn.Sender)
		amount += boxBalance
	} else {
		balances[txn.Sender] = has - amount
	}
	send.Payment(txn.Sender, amount, 0)
}

//tealgo:method
func SetPaused(on bool) { access.SetPaused(on) }

//tealgo:method
func Announce(digest [32]byte) {
	access.OnlyOwner()
	upgrade.Announce(Encode(digest))
}

//tealgo:method
func Cancel() {
	access.OnlyOwner()
	upgrade.Cancel()
}

//tealgo:bare call UpdateApplication
func Update() {
	access.OnlyOwner()
	upgrade.Check()
}

//tealgo:clear
func Clear() bool { return true }
