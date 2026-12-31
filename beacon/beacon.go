// Package beacon draws random values from an ARC-21 beacon for rounds that were
// fixed before anybody could know them. It checks no caller. See README.md in
// this directory. Tested, not audited.
//
//tealgo:package
package beacon

import "tealgo/arcs"

// Prefix begins the names of all boxes of this package. The contract must not
// use it for boxes of its own.
const Prefix = "beacon_"

// These fit the beacon of the Algorand Foundation, arcs.BeaconMainNet and
// arcs.BeaconTestNet, as it ran in December 2026.
const (
	Margin   uint64 = 16    // rounds between Fix and the round of the draw, at least
	Every    uint64 = 8     // it publishes one round of so many
	Patience uint64 = 1_000 // rounds before a draw without a value counts as missed
)

var beaconRounds = BoxMap[uint64, uint64](Prefix + "r")

// DrawBalance is what the box of a draw adds to the minimum balance of the
// application, in microAlgos.
const DrawBalance uint64 = 2_500 + 400*(len(Prefix)+1+SizeOf[uint64]()+SizeOf[uint64]())

var (
	ErrFixed = errors.New("the draw has a round already")
	ErrDraw  = errors.New("the draw has no round")
	ErrEarly = errors.New("the round of the draw is still to come")
	ErrValue = errors.New("the beacon gave no value of 32 bytes")
	ErrLate  = errors.New("the draw is not missed")
	ErrRange = errors.New("the range is empty")
)

// ahead is the first round that the beacon publishes after the margin.
func ahead() uint64 { return (global.Round + Margin + Every - 1) / Every * Every }

// Fix chooses the round of a draw and returns it. Nothing that has an influence on
// the result may change from now on. The round of a draw cannot be fixed twice.
func Fix(draw uint64) uint64 {
	Assert(!beaconRounds.Exists(draw), ErrFixed)
	round := ahead()
	beaconRounds[draw] = round
	return round
}

// Round of a draw that is fixed and not yet drawn.
func Round(draw uint64) uint64 {
	round, ok := beaconRounds[draw]
	Assert(ok, ErrDraw)
	return round
}

// data makes the value differ from that of other draws and applications.
func data(draw uint64) bytes { return Itob(app.ID) + Itob(draw) }

// Draw returns the 32 random bytes and forgets the draw, so it works once. It
// fails until the beacon has the value, and once the beacon has forgotten it.
// Everybody should be able to call it, see README.md.
func Draw(beacon, draw uint64) bytes {
	round := Round(draw)
	Assert(global.Round > round, ErrEarly)
	delete(beaconRounds, draw)
	value := arcs.Random(beacon, round, data(draw))
	Assert(len(value) == 32, ErrValue)
	return value
}

// Missed tells whether the beacon has no value although Patience is over. As long
// as it has one the draw is not missed, however late it is.
func Missed(beacon, draw uint64) bool {
	round := Round(draw)
	if global.Round <= round+Patience {
		return false
	}
	return len(arcs.Beacon{ApplicationID: beacon, Fee: 0}.Get(round, data(draw))) == 0
}

// Drop forgets a missed draw, for example before a refund.
func Drop(beacon, draw uint64) {
	Assert(Missed(beacon, draw), ErrLate)
	delete(beaconRounds, draw)
}

// Renew gives a missed draw a new round and returns it. That is a second chance
// for whoever did not like the first value, see README.md.
func Renew(beacon, draw uint64) uint64 {
	Drop(beacon, draw)
	return Fix(draw)
}

// Pick returns number i of a drawn value, evenly from 0 to n-1. Different i give
// independent numbers, which can be equal.
func Pick(value bytes, i, n uint64) uint64 {
	Assert(n > 0, ErrRange)
	h := Hash(sha512_256, value+Itob(i))
	// 128 bits, so no number is preferred by more than 1 in 2^64.
	_, _, _, rest := DivModWide(ExtractUint64(h, 0), ExtractUint64(h, 8), 0, n)
	return rest
}
