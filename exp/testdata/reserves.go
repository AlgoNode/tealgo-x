// This example tracks virtual balances only and never moves funds.
//
//tealgo:app
package pool

import "tealgo.dev/x/exp/reserves"

var x = Global[uint64]("x")
var y = Global[uint64]("y")
var a = Global[uint64]("a")
var b = Global[uint64]("b")
var last = Global[uint64]("last")

//tealgo:create
func Create() {
	x = 1_000
	y = 2_000
	a = 0
	b = 0
	last = 0
}

//tealgo:readonly
func Active(total, num, den uint64) uint64 {
	return reserves.Active(total, num, den)
}

//tealgo:readonly
func Open(tx, ty, ax, ay, prev, round, num, den uint64) (uint64, uint64) {
	return reserves.Open(tx, ty, ax, ay, prev, round, num, den)
}

//tealgo:readonly
func Quote(ax, ay, amount uint64) uint64 {
	return reserves.Quote(ax, ay, amount)
}

//tealgo:readonly
func Swap(tx, ty, ax, ay, amount, least uint64) (uint64, uint64, uint64, uint64, uint64) {
	return reserves.Swap(tx, ty, ax, ay, amount, least)
}

// Trade sells x for y, with a fixed quarter of the pool each round.
//
//tealgo:method
func Trade(amount, least uint64) (out uint64) {
	Assert(txn.Sender == app.Creator && least > 0 && x > 0, "invalid trade")
	ax, ay := reserves.Open(x, y, a, b, last, global.Round, 1, 4)
	x, y, a, b, out = reserves.Swap(x, y, ax, ay, amount, least)
	last = global.Round
	return
}

// TradeBack sells y for x, in the same round from the same active balances.
//
//tealgo:method
func TradeBack(amount, least uint64) (out uint64) {
	Assert(txn.Sender == app.Creator && least > 0 && x > 0, "invalid trade")
	ax, ay := reserves.Open(x, y, a, b, last, global.Round, 1, 4)
	y, x, b, a, out = reserves.Swap(y, x, ay, ax, amount, least)
	last = global.Round
	return
}

// Retire the virtual pool and report both residual balances once.
//
//tealgo:method
func Retire() (uint64, uint64) {
	Assert(txn.Sender == app.Creator && x > 0, "cannot retire")
	rx, ry := x, y
	x = 0
	y = 0
	a = 0
	b = 0
	return rx, ry
}

//tealgo:clear
func Clear() bool { return true }
