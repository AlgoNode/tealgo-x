// The package quota with raw arguments, for each exported function. The examples
// check some inputs before the package does. Only for tests.
//
//tealgo:app
package checks

import "tealgo.dev/x/exp/quota"

//tealgo:create
func Create() {}

//tealgo:method
func Droop(supporters, voters, seats, size uint64) bool {
	return quota.Droop(supporters, voters, seats, size)
}

//tealgo:method
func Supports(ballot, winners, proposal uint64) bool {
	return quota.Supports(ballot, winners, proposal)
}

//tealgo:method
func AddSupport(seen, eligible, voter, ballot, winners, proposal uint64) uint64 {
	return quota.AddSupport(seen, eligible, voter, ballot, winners, proposal)
}

//tealgo:method
func Blocks(seen, eligible, winners, proposal uint64) bool {
	return quota.Blocks(seen, eligible, winners, proposal)
}

//tealgo:clear
func Clear() bool { return true }
