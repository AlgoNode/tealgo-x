// The package matching with raw arguments, for each exported function. The examples
// check some inputs before the package does. Only for tests.
//
//tealgo:app
package checks

import "tealgo.dev/x/exp/matching"

//tealgo:create
func Create() {}

//tealgo:method
func Greedy(a, b uint64) uint64 { return matching.Greedy(a, b) }

//tealgo:method
func Fractional(a, b, capacity uint64) uint64 { return matching.Fractional(a, b, capacity) }

//tealgo:method
func Verify(a, b, capacity, fill uint64) bool { return matching.Verify(a, b, capacity, fill) }

//tealgo:method
func Residual(a, b, fill uint64) (uint64, uint64) { return matching.Residual(a, b, fill) }

//tealgo:clear
func Clear() bool { return true }
