// Package vault keeps Algos of its users. The owner can replace the program, but
// only by one that was announced a week before. Everybody who does not like it can
// withdraw in that time. The announcement can be seen in the state and the logs.
//
// REVISION stands for real changes of the program.
//
//tealgo:app global=4,3
package vault

import (
	"tealgo.dev/x/upgrade"
	"tealgo/access"
	"tealgo/guard"
	"tealgo/ledger"
	"tealgo/send"
)

const revision = Template[uint64]("REVISION")

var balances = BoxMap[address, uint64]("b")

const boxBalance = 2_500 + 400*(1+32+8)

// Create comes before anything else. After it somebody has to put in the minimum
// balance of the account, 0.1 Algos, and leave it there. Otherwise the last user
// cannot take out all of his money.
//
//tealgo:create
func Create() {
	access.Start(txn.Sender)
	upgrade.Start(ledger.Week, 2*ledger.Week)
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

// Withdraw works in every state of an update.
//
//tealgo:method
func Withdraw() uint64 {
	amount := balances[txn.Sender] + boxBalance
	delete(balances, txn.Sender)
	send.Payment(txn.Sender, amount, 0)
	return amount
}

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

// Update installs what was announced. The new program needs this route and the
// package too, or it can never be updated, or at any time.
//
//tealgo:bare call UpdateApplication
func Update() {
	access.OnlyOwner()
	upgrade.Check()
}

//tealgo:readonly
func Revision() uint64 { return revision }

//tealgo:clear
func Clear() bool { return true }
