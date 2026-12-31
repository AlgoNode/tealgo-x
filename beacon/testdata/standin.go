// Package standin takes the place of the beacon of the Algorand Foundation in
// tests. Like that one it publishes every eighth round, gives the rounds in
// between a value with the next published one, and forgets old rounds. Its values
// are no secret. A switch stops it, another one makes its answers too short.
//
//tealgo:app
package standin

const (
	kept = 1_500
	step = 8 // rounds from one published value to the next
)

var stopped = Global[uint64]("stopped") // the round from which nothing is published
var short = Global[uint64]("short")

//tealgo:create
func Create() {
	stopped = 1 << 62
	short = 0
}

//tealgo:method
func Stop() { stopped = global.Round }

//tealgo:method
func Shorten() { short = 1 }

func value(round uint64, data bytes) bytes {
	published := (round + (step - 1)) / step * step
	if published >= global.Round || published >= stopped || global.Round > round+kept {
		return ""
	}
	return Extract(Hash(sha512_256, Itob(round)+data), 0, 32-short)
}

//tealgo:method
func Get(round uint64, user_data bytes) bytes { return value(round, user_data) }

//tealgo:method
func Must_get(round uint64, user_data bytes) bytes {
	found := value(round, user_data)
	Assert(len(found) != 0, "no value")
	return found
}

//tealgo:clear
func Clear() bool { return true }
