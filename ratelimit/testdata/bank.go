// Package bank keeps an asset for its users. All of them together can take out
// only a fixed amount in a day. If a mistake or a stolen key lets somebody take
// what is not his, most of the money is still there when it is noticed.
//
//tealgo:app global=3,2
package bank

import (
	"tealgo.dev/x/ratelimit"
	"tealgo/access"
	"tealgo/asa"
	"tealgo/guard"
	"tealgo/ledger"
	"tealgo/send"
)

const (
	out        = "out" // the key of the only limit
	accountBox = 2_500 + 400*(1+32+8)
)

var (
	held     = Global[uint64]("asset")
	daily    = Global[uint64]("daily")
	balances = BoxMap[address, uint64]("b")
)

// Create fixes the limit for good. The owner can only pause withdrawals.
//
//tealgo:create
func Create(id, perDay uint64) {
	Assert(perDay > 0, "nobody could withdraw")
	access.Start(txn.Sender)
	held = id
	daily = perDay
}

// Setup opts in to the asset. The account of the bank needs its minimum balance
// and that of the limit before.
//
//tealgo:method
func Setup() {
	access.OnlyOwner()
	asa.OptIn(held)
}

// Open makes the box of an account, which has to pay for it.
//
//tealgo:method
func Open(payment pay) {
	guard.Payment(payment, txn.Sender, app.Address, accountBox)
	Assert(!balances.Exists(txn.Sender), "has an account")
	balances[txn.Sender] = 0
}

//tealgo:method
func Deposit(tokens axfer) uint64 {
	guard.AssetTransfer(tokens, txn.Sender, app.Address, held, tokens.AssetAmount)
	balances[txn.Sender] += tokens.AssetAmount
	return balances[txn.Sender]
}

// Withdraw fails if the limit is used up. Try a smaller amount, see Left, or wait.
//
//tealgo:method
func Withdraw(amount uint64) {
	access.Running()
	Assert(amount <= balances[txn.Sender], "more than there is")
	ratelimit.Use(out, amount, daily, ledger.Day)
	balances[txn.Sender] -= amount
	send.Asset(held, txn.Sender, amount, 0)
}

//tealgo:readonly
func Left() uint64 { return ratelimit.Left(out, daily, ledger.Day) }

//tealgo:method
func SetPaused(on bool) { access.SetPaused(on) }

//tealgo:clear
func Clear() bool { return true }
