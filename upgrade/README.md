# upgrade · updates that users see coming

A contract that its owner can update at any time is as safe as that owner. This package lets the owner update only to a program that was announced some time before. Whoever does not like it can take out the money while the announcement waits.

**Tested by us, not audited.** The package is not in the standard library, and the changelog of TealGo 0.9 does not cover it.

```go
//tealgo:create
func Create() {
	access.Start(txn.Sender)
	upgrade.Start(ledger.Week, 2*ledger.Week) // wait a week, then two weeks to do it
}

//tealgo:method
func Announce(digest [32]byte) {
	access.OnlyOwner()
	upgrade.Announce(Encode(digest))
}

//tealgo:bare call UpdateApplication
func Update() {
	access.OnlyOwner()
	upgrade.Check()
}
```

[testdata/vault.go](testdata/vault.go) is a complete small contract that keeps Algos of its users, with these three methods and one to cancel. [testdata/limited.go](testdata/limited.go) adds [a limit on withdrawals](#together-with-a-limit).

## Functions

| Function | What it does |
|---|---|
| `Start(delay, window)` | Sets the seconds that an announcement waits, and the seconds after that in which the update is allowed. Once, at the creation |
| `Announce(digest)` | Names the next programs. It takes the place of an earlier announcement, and the wait starts again |
| `Cancel()` | Takes the announcement back |
| `Check()` | For the route of `UpdateApplication`: fails unless this transaction installs what was announced, in its time. Then the announcement is used up |
| `Announced() (bytes, uint64)` | The digest and the time from which it is allowed, or empty and 0 |
| `Pending() bool` | Whether an announced update can still come: from the announcement to the end of the window |
| `Rules() (uint64, uint64)` | The delay and the window |
| `Digest() bytes` | The digest of the programs in this transaction |

| Call | Result |
|---|---|
| `Start` twice | Fails: the delay is set already |
| `Start` with 0 for one of the times | Fails: the delay and the window need at least one second |
| `Start` with more than ten years for one of the times, the constant `Longest` | Fails: the delay and the window can be ten years at most |
| `Announce` with another number of bytes | Fails: a digest has 32 bytes |
| `Cancel` or `Check` without an announcement | Fails: no update is announced |
| `Check` before the delay is over | Fails: the update has to wait |
| `Check` after the window | Fails: the announcement is too old |
| `Check` with another approval or clear program, other extra pages or another global schema | Fails: another program than announced |

There is no function to change the delay. That needs an update, which has to wait itself.

`Announce`, `Cancel` and `Check` emit the events `UpgradeAnnounced(byte[32],uint64,uint64)` with the digest and the first and last second, `UpgradeCancelled(byte[32])` and `UpgradeDone(byte[32])`.

## Digest

The owner computes the digest of the new build before the announcement. Users do the same with the published source and compare it with the state of the application.

It is the SHA-512/256 hash of these bytes one after the other: the number of approval pages, the SHA-512/256 hash of every page of 4,096 bytes of the approval and then of the clear program, the extra pages, the global integer slots and the global byte slots of the update. All numbers have 8 bytes. The last three are zero if the update leaves pages and schema as they are, which is the rule. In Go:

```go
func UpgradeDigest(approval, clear []byte, extraPages, globalInts, globalBytes uint64) [32]byte {
	pages := slices.Collect(slices.Chunk(approval, 4096))
	data := binary.BigEndian.AppendUint64(nil, uint64(len(pages)))
	for page := range slices.Values(slices.AppendSeq(pages, slices.Chunk(clear, 4096))) {
		hash := sha512.Sum512_256(page)
		data = append(data, hash[:]...)
	}
	for _, n := range []uint64{extraPages, globalInts, globalBytes} {
		data = binary.BigEndian.AppendUint64(data, n)
	}
	return sha512.Sum512_256(data)
}
```

## State

The package has four entries of global state: `upgrade_delay`, `upgrade_window` and `upgrade_from` are integers, `upgrade_digest` is bytes. **Add 3 integers and 1 byte slot to `global=` of the contract.** It must not use keys that begin with `upgrade_`, the constant `Prefix`. State and not a box, so that an update needs no references.

## What can go wrong with money

- **The delay helps only if users can leave.** Withdrawals must work while an update waits, also when the contract is paused.
- **A common limit on withdrawals takes the delay away.** Whoever holds the key of the owner announces his program, takes his own money in and out until the limit is used up, and does that again until the update is allowed. Nobody else gets out. See [below](#together-with-a-limit).
- **Close the other ways.** An owner who can delete the application, rekey its account, or move the money by a method of its own needs no update. The delay says nothing about these.
- **The new program can drop the delay.** Every program needs the route with `Check` again. Without the route it can never be updated, with the route and without `Check` at any time. So users have to read what is announced. The state of the package stays with an update.
- **A digest says nothing by itself.** Publish the source and the build options with the announcement. If nobody can build the announced program, users should leave.
- **Watch the announcements.** Somebody must look at the state or the events and tell the others. Choose a delay in which users really notice.
- **A stolen key of the owner** can announce a program too, and the delay then is the time to notice. `Cancel` by the same key does not help against the thief, who announces again. If that matters, let a second account cancel.
- **The time** is that of the last block. It can be some seconds off, so choose days and not minutes.
- **A mistake in the contract** cannot be repaired before the delay is over. A pause that stops new deposits, but not withdrawals, helps in the meantime.
- **Left to the contract:** who is the owner, the pause, and how users leave.

## Together with a limit

A contract with this package and [ratelimit](../ratelimit/README.md), or any other limit that users share, must not apply it while an update can come. The same holds for a pause:

```go
	if !upgrade.Pending() { // everybody can leave before an update
		access.Running()
		ratelimit.Use(out, amount, daily, ledger.Day)
	}
```

`TestUpgradeLimited` makes the attack. Without the first line a user with five times the daily limit still has all of it here when the update comes. With it he can leave at any time.

**What this gives up.** An announcement lifts the limit at once, for the delay and the window.

- The limit no longer protects from somebody who has the key of the owner. He can announce any digest to lift it, and again before the window ends. If he also knows a way to take what is not his, he gets all of it at once. So let another account announce than the one for daily work, best one with several signers.
- While an honest update waits, the limit protects nobody. So choose a short window, a day and not two weeks, and `Cancel` what will not be installed.

An announcement whose window is over lifts nothing any more. That is why the contract has to ask `Pending` and not `Announced`, which still returns the old digest.

If the limit has to hold in all cases, do not use both. Then either the owner cannot update, or users cannot count on leaving before it.

The idea of a delay with a stored hash is known from several contracts on Algorand, for example the library of [Folks Finance](https://github.com/Folks-Finance/algorand-smart-contract-library) (MIT). This code is our own.

## Cost

Units of the opcode budget. The test contract has a route for each function but `Digest`.

| | AVM 13 | AVM 14 |
|---|---:|---:|
| Bytes of the test contract with all functions | 614 | 614 |
| `Start` | 53 | 65 |
| `Announce` | 67 | 79 |
| `Cancel` | 42 | 54 |
| `Pending` | 44 | 57 |
| `Check` of a program of 4,000 bytes | 256 | 321 |

## Tests

[The tests](../test/upgrade_test.go) run on a private node with the rules for AVM 13 and 14:

- Random announcements, cancellations and updates, with the seconds around each limit. Result, state and events are compared after each call.
- Updates with programs of 4 to 5,000 bytes, on both sides of a page. For each one the nearly equal ones are refused: one byte changed in either program, the two exchanged, other pages, another schema.
- The vault with money in it: two updates one after the other, a withdrawal one second before an update, and the balances after it.
- The vault with a daily limit and a thief who has the key of the owner. With the usual check of the limit nobody gets out before his update, with `Pending` everybody does. After the window and after `Cancel` the limit holds again.
- [Broken copies](../mutants.sh) of the package and both contracts.

```sh
cd test && go test -run Upgrade .
```
