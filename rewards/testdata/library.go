// Package library calls package rewards with numbers only and moves nothing. It
// is for the tests: everybody can do everything.
//
//tealgo:app
package library

import "tealgo.dev/x/rewards"

//tealgo:create
func Create() {}

//tealgo:method
func Start(pool uint64) { rewards.Start(pool) }

//tealgo:method
func End(pool uint64) uint64 { return rewards.End(pool) }

//tealgo:method
func Add(pool uint64, who address, shares uint64) { rewards.Add(pool, who, shares) }

//tealgo:method
func Remove(pool uint64, who address, shares uint64) { rewards.Remove(pool, who, shares) }

//tealgo:method
func Take(pool uint64, who address) uint64 { return rewards.Take(pool, who) }

//tealgo:method
func Share(pool, amount uint64) { rewards.Share(pool, amount) }

//tealgo:method
func Stream(pool, amount, seconds uint64) { rewards.Stream(pool, amount, seconds) }

//tealgo:method
func Stop(pool uint64) uint64 { return rewards.Stop(pool) }

//tealgo:readonly
func Claimable(pool uint64, who address) uint64 { return rewards.Claimable(pool, who) }

//tealgo:readonly
func Shares(pool uint64, who address) uint64 { return rewards.Shares(pool, who) }

//tealgo:readonly
func Known(pool uint64, who address) bool { return rewards.Known(pool, who) }

//tealgo:readonly
func Total(pool uint64) uint64 { return rewards.Total(pool) }

//tealgo:readonly
func Unpaid(pool uint64) uint64 { return rewards.Unpaid(pool) }

//tealgo:readonly
func Balances() (uint64, uint64) { return rewards.PoolBalance, rewards.MemberBalance }

//tealgo:clear
func Clear() bool { return true }
