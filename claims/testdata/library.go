// Package library calls package claims with nothing at stake. It is for the
// tests: everybody can do everything.
//
//tealgo:app
package library

import (
	"tealgo.dev/x/claims"
	"tealgo/asa"
)

//tealgo:create
func Create() {}

//tealgo:method
func Setup(id uint64) { asa.OptIn(id) }

//tealgo:method
func Owe(id uint64, who address, amount uint64) { claims.Owe(id, who, amount) }

//tealgo:method
func Take(id uint64, who address) uint64 { return claims.Take(id, who) }

//tealgo:readonly
func Owed(id uint64, who address) uint64 { return claims.Owed(id, who) }

//tealgo:readonly
func Total(id uint64) uint64 { return claims.Total(id) }

//tealgo:readonly
func Free(id uint64) uint64 { return claims.Free(id) }

//tealgo:method
func Once(list, index uint64) { claims.Once(list, index) }

//tealgo:readonly
func Used(list, index uint64) bool { return claims.Used(list, index) }

//tealgo:method
func Forget(list, page uint64) { claims.Forget(list, page) }

//tealgo:readonly
func Balances() (uint64, uint64, uint64) {
	return claims.DebtBalance, claims.TotalBalance, claims.PageBalance
}

//tealgo:clear
func Clear() bool { return true }
