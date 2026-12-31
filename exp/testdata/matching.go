//tealgo:app
package quotes

import "tealgo.dev/x/exp/matching"

const (
	owners = 4
	all    = 1<<owners - 1 // a bit for each of them
)

//tealgo:create
func Create() { size = 0 }

//tealgo:readonly
func Greedy(a, b uint64) uint64 {
	return matching.Greedy(a, b)
}

//tealgo:readonly
func Fractional(a, b, capacity uint64) uint64 {
	return matching.Fractional(a, b, capacity)
}

//tealgo:readonly
func Verify(a, b, capacity, fill uint64) bool {
	return matching.Verify(a, b, capacity, fill)
}

//tealgo:readonly
func Residual(a, b, fill uint64) (uint64, uint64) {
	return matching.Residual(a, b, fill)
}

//tealgo:clear
func Clear() bool { return true }

// One unit price and lot size per book. All four owners consent to
// the same capacity and the fixed A-X, A-Y, B-X schedule.
var left = Global[bytes]("left")
var right = Global[bytes]("right")
var size = Global[uint64]("size")
var ready = Global[uint64]("ready")
var step = Global[uint64]("step")
var remA = Global[uint64]("a")
var remB = Global[uint64]("b")
var remX = Global[uint64]("x")
var remY = Global[uint64]("y")

//tealgo:method
func Schedule(a, b, x, y address, capacity uint64) {
	Assert(txn.Sender == app.Creator && size == 0 && capacity >= 2, "invalid book")
	Assert(a != Zero() && b != Zero() && x != Zero() && y != Zero(), "zero address")
	Assert(a != b && a != x && a != y && b != x && b != y && x != y, "duplicate")
	left = Encode(a) + Encode(b)
	right = Encode(x) + Encode(y)
	size = capacity
	remA = capacity
	remB = capacity
	remX = capacity
	remY = capacity
	ready = 0
	step = 0
}

//tealgo:method
func Authorize(slot uint64) uint64 {
	Assert(size > 0 && slot < owners, "no order")
	Assert(Extract(left+right, slot*32, 32) == Encode(txn.Sender), "not owner")
	bit := 1 << slot
	Assert(ready&bit == 0, "already authorized")
	ready |= bit
	return ready
}

//tealgo:method
func Execute(sequence uint64) uint64 {
	Assert(size > 0 && ready == all && sequence == step && step < 3, "out of order")
	a := remA
	b := remX
	// Two of them make a smaller program here than a switch or an else.
	if step == 1 {
		b = remY
	}
	if step == 2 {
		a = remB
	}
	fill := matching.Fractional(a, b, size)
	Assert(fill > 0, "empty trade")
	u, v := matching.Residual(a, b, fill)
	if step == 2 {
		remB = u
	} else {
		remA = u
	}
	if step == 1 {
		remY = v
	} else {
		remX = v
	}
	step++
	return fill
}
