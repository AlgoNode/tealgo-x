// Package ratelimit limits how much can pass in a time, for withdrawals and
// bridges. It keeps what was used, checks no caller and moves nothing. See
// README.md in this directory. Tested, not audited.
//
//tealgo:package
package ratelimit

// Prefix begins the names of all boxes of this package. The contract must not
// use it for boxes of its own.
const Prefix = "ratelimit_"

// What is used flows off evenly, so there is no moment at which a new period
// begins. Parts are 1/2^64 of a unit.
type ratelimitBucket struct {
	Used  uint64
	Parts uint64
	Last  uint64 // time of the last use
}

var ratelimitBuckets = BoxMap[bytes, ratelimitBucket](Prefix + "b")

// BucketBalance is what the box of a key adds to the minimum balance of the
// application, in microAlgos, and 400 more for each byte of the key.
const BucketBalance uint64 = 2_500 + 400*(len(Prefix)+1+2+SizeOf[ratelimitBucket]())

var (
	ErrLimit  = errors.New("over the limit")
	ErrPeriod = errors.New("the limit needs a time")
	ErrUsed   = errors.New("a part of the limit is used")
)

// flow takes off what became free until now: capacity in the given seconds.
func (b *ratelimitBucket) flow(capacity, seconds uint64) {
	Assert(seconds > 0, ErrPeriod)
	passed := global.LatestTimestamp - b.Last
	b.Last = global.LatestTimestamp
	if passed >= seconds {
		*b = ratelimitBucket{Last: global.LatestTimestamp} // one byte smaller than to set the other two
		return
	}
	high, low := MulWide(capacity, passed)
	_, units, _, rest := DivModWide(high, low, 0, seconds)
	_, parts, _, _ := DivModWide(rest, 0, 0, seconds)
	// Rounded down, so never more is free than the limit gives.
	borrow := 0
	if parts > b.Parts {
		borrow = 1
	}
	if units+borrow > b.Used {
		b.Used = 0
		b.Parts = 0
	} else {
		b.Used -= units + borrow
		b.Parts = SubWrap(b.Parts, parts)
	}
}

// free is the whole units that can pass now. If the limit was lowered, more than
// that can be used.
func (b ratelimitBucket) free(capacity uint64) uint64 {
	used := b.Used
	if b.Parts > 0 {
		used++
	}
	return capacity - min(used, capacity)
}

func current(key bytes, capacity, seconds uint64) ratelimitBucket {
	b := ratelimitBuckets.GetOr(key, ratelimitBucket{Last: global.LatestTimestamp})
	b.flow(capacity, seconds)
	return b
}

// Use counts an amount and fails if that is more than Left.
func Use(key bytes, amount, capacity, seconds uint64) {
	b := current(key, capacity, seconds)
	Assert(amount <= b.free(capacity), ErrLimit)
	b.Used += amount
	ratelimitBuckets[key] = b
}

// Left is what can pass now. It is the capacity if nothing passed for the whole
// time.
func Left(key bytes, capacity, seconds uint64) uint64 {
	return current(key, capacity, seconds).free(capacity)
}

// Drop deletes the box of a key once nothing is used any more, which changes
// nothing else. So everybody may do it.
func Drop(key bytes, capacity, seconds uint64) {
	b := current(key, capacity, seconds)
	Assert(b.Used == 0 && b.Parts == 0, ErrUsed) // Left does not tell with a capacity of 0
	delete(ratelimitBuckets, key)
}

// Reset makes the whole limit free at once. Only for callers who may lift it.
func Reset(key bytes) { delete(ratelimitBuckets, key) }
