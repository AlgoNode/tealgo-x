// The package fairshare with raw arguments, for each exported function. The examples
// check some inputs before the package does. Only for tests.
//
//tealgo:app
package checks

import "tealgo.dev/x/exp/fairshare"

//tealgo:create
func Create() {}

//tealgo:method
func Verify(plan bytes) bool { return fairshare.Verify(plan) }

//tealgo:method
func Snapshot(donors, projects, plan bytes, cutoff, deadline uint64) bytes {
	return fairshare.Snapshot(donors, projects, plan, cutoff, deadline)
}

//tealgo:clear
func Clear() bool { return true }
