// Package library calls package ratelimit with nothing at stake. It is for the
// tests: everybody can do everything.
//
//tealgo:app
package library

import "tealgo.dev/x/ratelimit"

//tealgo:create
func Create() {}

//tealgo:method
func Use(key bytes, amount, capacity, seconds uint64) {
	ratelimit.Use(key, amount, capacity, seconds)
}

//tealgo:readonly
func Left(key bytes, capacity, seconds uint64) uint64 {
	return ratelimit.Left(key, capacity, seconds)
}

//tealgo:method
func Drop(key bytes, capacity, seconds uint64) { ratelimit.Drop(key, capacity, seconds) }

//tealgo:method
func Reset(key bytes) { ratelimit.Reset(key) }

//tealgo:readonly
func BucketBalance() uint64 { return ratelimit.BucketBalance }

//tealgo:clear
func Clear() bool { return true }
