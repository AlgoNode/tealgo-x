// Package library calls package upgrade with nothing at stake. It is for the
// tests: everybody can do everything.
//
//tealgo:app global=3,1 extra=3
package library

import "tealgo.dev/x/upgrade"

//tealgo:create
func Create() {}

//tealgo:method
func Start(delay, window uint64) { upgrade.Start(delay, window) }

//tealgo:method
func Announce(digest bytes) { upgrade.Announce(digest) }

//tealgo:method
func Cancel() { upgrade.Cancel() }

//tealgo:bare call UpdateApplication
//tealgo:allow open-update "the caller is not what these tests look at"
func Update() { upgrade.Check() }

//tealgo:readonly
func Announced() (bytes, uint64) { return upgrade.Announced() }

//tealgo:readonly
func Pending() bool { return upgrade.Pending() }

//tealgo:readonly
func Rules() (uint64, uint64) { return upgrade.Rules() }

//tealgo:clear
func Clear() bool { return true }
