// The package reserves with raw arguments, for each exported function. The examples
// check some inputs before the package does. Only for tests.
//
//tealgo:app
package checks

import "tealgo.dev/x/exp/reserves"

//tealgo:create
func Create() {}

//tealgo:method
func Active(total, num, den uint64) uint64 { return reserves.Active(total, num, den) }

//tealgo:method
func Open(x, y, a, b, last, round, num, den uint64) (uint64, uint64) {
	return reserves.Open(x, y, a, b, last, round, num, den)
}

//tealgo:method
func Quote(a, b, amount uint64) uint64 { return reserves.Quote(a, b, amount) }

//tealgo:method
func Swap(x, y, a, b, amount, least uint64) (uint64, uint64, uint64, uint64, uint64) {
	return reserves.Swap(x, y, a, b, amount, least)
}

//tealgo:clear
func Clear() bool { return true }
