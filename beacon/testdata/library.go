// Package library calls package beacon with nothing at stake. It is for the
// tests: everybody can do everything.
//
//tealgo:app
package library

import "tealgo.dev/x/beacon"

//tealgo:create
func Create() {}

//tealgo:method
func Fix(draw uint64) uint64 { return beacon.Fix(draw) }

//tealgo:readonly
func Round(draw uint64) uint64 { return beacon.Round(draw) }

//tealgo:method
func Draw(source, draw uint64) bytes { return beacon.Draw(source, draw) }

//tealgo:method
func Missed(source, draw uint64) bool { return beacon.Missed(source, draw) }

//tealgo:method
func Drop(source, draw uint64) { beacon.Drop(source, draw) }

//tealgo:method
func Renew(source, draw uint64) uint64 { return beacon.Renew(source, draw) }

//tealgo:readonly
func Pick(value bytes, i, n uint64) uint64 { return beacon.Pick(value, i, n) }

//tealgo:readonly
func DrawBalance() uint64 { return beacon.DrawBalance }

//tealgo:clear
func Clear() bool { return true }
