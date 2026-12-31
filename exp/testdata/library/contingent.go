// The package contingent with raw arguments, for each exported function. The examples
// check some inputs before the package does. Only for tests.
//
//tealgo:app
package checks

import "tealgo.dev/x/exp/contingent"

//tealgo:create
func Create() {}

//tealgo:method
func FailureReserve(threshold, bonus uint64) uint64 {
	return contingent.FailureReserve(threshold, bonus)
}

//tealgo:method
func Reserve(threshold, price, bonus uint64) uint64 {
	return contingent.Reserve(threshold, price, bonus)
}

//tealgo:method
func Succeeded(accepted, owners, threshold uint64) bool {
	return contingent.Succeeded(accepted, owners, threshold)
}

//tealgo:method
func Accept(accepted, owners, threshold, owner uint64) uint64 {
	return contingent.Accept(accepted, owners, threshold, owner)
}

//tealgo:method
func Claim(closed bool, accepted, claimed, owners, threshold, owner, price, bonus uint64) (uint64, uint64) {
	return contingent.Claim(closed, accepted, claimed, owners, threshold, owner, price, bonus)
}

//tealgo:method
func Terms(price, bonus, ceiling uint64) bool { return contingent.Terms(price, bonus, ceiling) }

//tealgo:clear
func Clear() bool { return true }
