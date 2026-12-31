//tealgo:app
package challenge

import "tealgo.dev/x/exp/quota"

const (
	places = 3
	all    = 1<<places - 1 // a bit for each voter
)

//tealgo:create
func Create() {
	end = 0
	selected = 0
}

//tealgo:readonly
func Droop(supporters, voters, seats, size uint64) bool {
	return quota.Droop(supporters, voters, seats, size)
}

//tealgo:readonly
func Supports(ballot, winners, proposal uint64) bool {
	return quota.Supports(ballot, winners, proposal)
}

//tealgo:readonly
func AddSupport(seen, eligible, voter, ballot, winners, proposal uint64) uint64 {
	return quota.AddSupport(seen, eligible, voter, ballot, winners, proposal)
}

//tealgo:readonly
func Blocks(seen, eligible, winners, proposal uint64) bool {
	return quota.Blocks(seen, eligible, winners, proposal)
}

//tealgo:clear
func Clear() bool { return true }

var roster = Global[bytes]("roster")
var end = Global[uint64]("end")
var projects = Global[uint64]("projects")
var selected = Global[uint64]("selected")
var voted = Global[uint64]("voted")
var ballots = Global[bytes]("ballots")

// Three voters. Each votes once, before the winners are known.
//
//tealgo:method
func Election(a, b, c address, universe, rounds uint64) {
	Assert(txn.Sender == app.Creator && end == 0 && rounds > 0, "invalid election")
	Assert(a != Zero() && b != Zero() && c != Zero() && a != b && a != c && b != c, "invalid roster")
	roster = Encode(a) + Encode(b) + Encode(c)
	projects = universe
	ballots = ZeroBytes(8 * places)
	voted = 0
	end = global.Round + rounds + 1
}

//tealgo:method
func Vote(slot, ballot uint64) {
	Assert(global.Round < end && ballot&projects == ballot, "invalid ballot")
	Assert(slot < places && Extract(roster, slot*32, 32) == Encode(txn.Sender), "wrong sender")
	bit := 1 << slot
	Assert(voted&bit == 0, "already voted")
	ballots = Replace(ballots, 8*slot, Itob(ballot))
	voted |= bit
}

// Select names the two winners after the last ballot, once.
//
//tealgo:method
func Select(one, two uint64) {
	Assert(txn.Sender == app.Creator && end > 0 && global.Round >= end && selected == 0, "invalid selection")
	Assert(one < 64 && two < 64 && one != two, "invalid seats")
	winners := 1<<one | 1<<two
	Assert(winners&projects == winners, "outside election")
	selected = winners
}

//tealgo:readonly
func Challenge(proposal uint64) bool {
	Assert(selected > 0 && proposal&projects == proposal, "invalid challenge")
	seen := 0
	for i := range places {
		if quota.Supports(ExtractUint64(ballots, 8*i), selected, proposal) {
			seen |= 1 << i
		}
	}
	return quota.Blocks(seen, all, selected, proposal)
}
