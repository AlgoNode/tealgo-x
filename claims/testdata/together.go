// Package together owes one asset in two packages, claims and rewards. It is for
// the tests: everybody can do everything.
//
//tealgo:app
package together

import (
	"tealgo.dev/x/claims"
	"tealgo.dev/x/rewards"
	"tealgo/asa"
	"tealgo/send"
)

const pool = 0

//tealgo:create
func Create() {}

//tealgo:method
func Setup(id uint64) {
	rewards.Start(pool)
	asa.OptIn(id)
}

//tealgo:method
func Add(who address, shares uint64) { rewards.Add(pool, who, shares) }

//tealgo:method
func Stream(amount, seconds uint64) { rewards.Stream(pool, amount, seconds) }

//tealgo:method
func Owe(id uint64, who address, amount uint64) { claims.Owe(id, who, amount) }

//tealgo:readonly
func Free(id uint64) uint64 { return claims.Free(id) }

// Sweep takes only what neither of the packages owes. If the shares were units of
// the same asset, they would count too.
//
//tealgo:method
func Sweep(id uint64) uint64 {
	free := claims.Free(id)
	free -= min(free, rewards.Unpaid(pool))
	send.Asset(id, txn.Sender, free, 0)
	return free
}

//tealgo:method
func Take(id uint64) uint64 {
	amount := claims.Take(id, txn.Sender)
	send.Asset(id, txn.Sender, amount, 0)
	return amount
}

//tealgo:method
func Reward(id uint64) uint64 {
	amount := rewards.Take(pool, txn.Sender)
	send.Asset(id, txn.Sender, amount, 0)
	return amount
}

//tealgo:clear
func Clear() bool { return true }
