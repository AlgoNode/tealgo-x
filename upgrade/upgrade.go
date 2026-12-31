// Package upgrade lets a contract be updated only to programs that were announced
// some time before. It keeps the announcement and checks no caller. See README.md
// in this directory. Tested, not audited.
//
//tealgo:package
package upgrade

import "tealgo/ledger"

// Prefix begins the keys of all global state of this package. The contract must
// not use it for keys of its own.
const Prefix = "upgrade_"

// Longest is the longest delay and window, in seconds. A mistake in the unit could
// otherwise lock the program for good.
const Longest uint64 = 3_652 * ledger.Day

var (
	upgradeDelay  = Global[uint64](Prefix + "delay")
	upgradeWindow = Global[uint64](Prefix + "window")
	upgradeFrom   = Global[uint64](Prefix + "from") // when the announced update is allowed
	upgradeDigest = Global[bytes](Prefix + "digest")
)

var (
	ErrRules   = errors.New("the delay and the window need at least one second")
	ErrLong    = errors.New("the delay and the window can be ten years at most")
	ErrStarted = errors.New("the delay is set already")
	ErrDigest  = errors.New("a digest has 32 bytes")
	ErrNone    = errors.New("no update is announced")
	ErrEarly   = errors.New("the update has to wait")
	ErrLate    = errors.New("the announcement is too old")
	ErrProgram = errors.New("another program than announced")
)

type UpgradeAnnounced struct {
	digest [32]byte
	from   uint64
	until  uint64
}

type UpgradeCancelled struct{ digest [32]byte }

type UpgradeDone struct{ digest [32]byte }

// Start sets the seconds that an announcement has to wait, and the seconds after
// that in which the update is allowed. It works once, so call it at the creation.
func Start(delay, window uint64) {
	Assert(!upgradeDelay.Exists(), ErrStarted)
	Assert(delay > 0 && window > 0, ErrRules)
	Assert(delay <= Longest && window <= Longest, ErrLong)
	upgradeDelay = delay
	upgradeWindow = window
}

// Announce names the next programs by their digest, see Digest. It takes the
// place of an earlier announcement, and the wait starts again.
func Announce(digest bytes) {
	Assert(len(digest) == 32, ErrDigest)
	from := global.LatestTimestamp + upgradeDelay
	upgradeDigest = digest
	upgradeFrom = from
	Emit(UpgradeAnnounced{digest: Decode[[32]byte](digest), from: from, until: from + upgradeWindow})
}

// Cancel takes the announcement back.
func Cancel() { Emit(UpgradeCancelled{digest: Decode[[32]byte](forget())}) }

func forget() bytes {
	digest, ok := upgradeDigest.Get()
	Assert(ok, ErrNone)
	upgradeDigest.Delete()
	upgradeFrom.Delete()
	return digest
}

// Check belongs into the route for UpdateApplication. It fails unless this
// transaction installs exactly what was announced, at a time that is allowed.
// Then the announcement is used up.
func Check() {
	Assert(upgradeDigest.Exists(), ErrNone)
	from := upgradeFrom
	Assert(global.LatestTimestamp >= from, ErrEarly)
	Assert(global.LatestTimestamp <= from+upgradeWindow, ErrLate)
	digest := Digest()
	Assert(forget() == digest, ErrProgram)
	Emit(UpgradeDone{digest: Decode[[32]byte](digest)})
}

// Digest of the programs, pages and global schema that this transaction installs:
// the hash of the number of approval pages, the hash of each page of 4,096 bytes
// of both programs, the extra pages, and the integer and byte slots.
func Digest() bytes {
	pages := Itob(txn.NumApprovalProgramPages)
	for i := range txn.NumApprovalProgramPages {
		pages += Hash(sha512_256, txn.ApprovalProgramPages[i])
	}
	for i := range txn.NumClearStateProgramPages {
		pages += Hash(sha512_256, txn.ClearStateProgramPages[i])
	}
	return Hash(sha512_256, pages+Itob(txn.ExtraProgramPages)+Itob(txn.GlobalNumUint)+Itob(txn.GlobalNumByteSlice))
}

// Announced is the digest of the next programs and the time from which they are
// allowed, or empty and zero.
func Announced() (bytes, uint64) { return upgradeDigest.GetOr(""), upgradeFrom.GetOr(0) }

// Pending tells whether an announced update can still come: from the announcement
// to the end of its window. In that time nothing may hold users back, see README.md.
func Pending() bool {
	return upgradeDigest.Exists() && global.LatestTimestamp <= upgradeFrom+upgradeWindow
}

// Rules are the delay and the window in seconds.
func Rules() (uint64, uint64) { return upgradeDelay, upgradeWindow }
