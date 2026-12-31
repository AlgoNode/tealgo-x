// The package netting with raw arguments, for each exported function. The examples
// check some inputs before the package does. Only for tests.
//
//tealgo:app
package checks

import "tealgo.dev/x/exp/netting"

//tealgo:create
func Create() {}

//tealgo:method
func Cycle3(ab, bc, ca uint64) uint64 { return netting.Cycle3(ab, bc, ca) }

//tealgo:method
func Cycle4(ab, bc, cd, da uint64) uint64 { return netting.Cycle4(ab, bc, cd, da) }

//tealgo:method
func Cycle8(ab, bc, cd, de, ef, fg, gh, ha uint64) uint64 {
	return netting.Cycle8(ab, bc, cd, de, ef, fg, gh, ha)
}

//tealgo:method
func Settle(parties, debts bytes) bytes { return netting.Settle(parties, debts) }

//tealgo:method
func Verify(parties, debts, residuals bytes) bool {
	return netting.Verify(parties, debts, residuals)
}

//tealgo:clear
func Clear() bool { return true }
