# beacon · random values from a round that was fixed before

A contract that needs a random number fixes a round that is still to come, waits, and then takes the value of that round from a beacon of [ARC-21](https://github.com/algorandfoundation/ARCs/blob/main/ARCs/arc-0021.md). The package keeps the round, gives a value once, and tells when a draw was missed.

**Tested by us, not audited.** The package is not in the standard library, and the changelog of TealGo 0.9 does not cover it. The library has the plain call, `arcs.Random`.

```go
//tealgo:method
func Close() uint64 {
	// no more bets from here on
	return beacon.Fix(0)
}

//tealgo:method
func Draw() {
	value := beacon.Draw(source, 0) // source is the application ID of the beacon
	winner = tickets[beacon.Pick(value, 0, sold)]
}
```

[testdata/raffle.go](testdata/raffle.go) is a complete small raffle: tickets, a draw, a prize that is claimed later, and all money back if the beacon has no value.

## Functions

`beacon` is the application ID of the beacon. Store it when the contract is created, and never take it from the caller. `draw` is a number that the contract chooses, such as a game, or 0 for its only draw.

| Function | What it does |
|---|---|
| `Fix(draw) uint64` | Chooses the round of a draw and returns it |
| `Round(draw) uint64` | That round, until the draw is made or dropped |
| `Draw(beacon, draw) bytes` | The 32 random bytes. It works once, then the draw is gone |
| `Missed(beacon, draw) bool` | Whether the beacon has no value although 1,000 rounds are over |
| `Drop(beacon, draw)` | Forgets a missed draw, for example before a refund |
| `Renew(beacon, draw) uint64` | Gives a missed draw a new round |
| `Pick(value, i, n) uint64` | Number `i` of a value, evenly from 0 to n-1. Different `i` are independent |

| Call | Result |
|---|---|
| `Fix` twice | Fails: the draw has a round already |
| Any other function of a draw without `Fix` before, or after `Draw` | Fails: the draw has no round |
| `Draw` before the round is over | Fails: the round of the draw is still to come |
| `Draw` while the beacon has no value | Fails in the beacon |
| `Draw` with an application that answers something else | Fails: the beacon gave no value of 32 bytes |
| `Drop` or `Renew` while the beacon has a value, or up to 1,000 rounds after the round | Fails: the draw is not missed |
| `Pick` with n = 0 | Fails: the range is empty |

`Draw`, `Missed`, `Drop` and `Renew` call the beacon. The caller pays one more minimum fee and names the application of the beacon.

## Which beacon

The numbers fit **the beacon of the Algorand Foundation**, application 1615566206 on MainNet and 600011887 on TestNet, the constants `arcs.BeaconMainNet` and `arcs.BeaconTestNet` of the library. In December 2026 it published one round of eight and kept about 1,500 rounds, a little more than an hour. Another beacon of ARC-21 works too, but look at its numbers first.

| Constant | Value | Why |
|---|---:|---|
| `Margin` | 16 | Rounds between `Fix` and the round of the draw, at least |
| `Every` | 8 | The round of a draw is a multiple of it, so that the value comes at once |
| `Patience` | 1,000 | Rounds after which a draw without a value counts as missed. The beacon keeps values for longer, so `Missed` also asks it |

**Why a margin.** The value comes from the seed of a block. Whoever proposes one of the last blocks before it knows a part of the future a little earlier, and can drop a block that he does not like. To know the seed far ahead somebody must propose nearly all blocks in between. With 16 to 23 rounds, about a minute, that is out of reach for an account with a small part of the stake. **It is no proof.** Somebody who proposes the block of the round itself can still give up his block, and get another value once. If much more is at stake than a block pays, use several rounds or no block at all.

The seeds and the program of the beacon are public, but its key is not. So its operator knows a value first, and could keep it back. It cannot choose another one.

## What can go wrong with money

- **Everything that has an influence has to be fixed before `Fix`:** bets, number of tickets, prizes, the draw. A bet that can still be placed or taken back afterwards is a bet on a known result.
- **A missed draw is a second chance.** Everybody can see the value for an hour. If only the loser can call the draw, he waits until the value is gone and gets a new round. So let everybody call `Draw`, and let somebody who gains from the value have the time to do it.
- **Decide what a missed draw means.** A refund is the simplest answer, as in the example. If only one side can draw, a missed draw has to count as lost for that side. `Renew` is right only if somebody who gains from the first value could have drawn it.
- **Do not pay in the draw.** A winner who cannot be paid at that moment would block it until the value is gone. Store the winner and let him claim.
- **`Draw` checks no caller**, and neither do `Drop` and `Renew`. All of them are safe for everybody as long as the rules above hold.
- **A draw with money must not depend on the caller.** The package mixes only the application and the number of the draw into the value, nothing that comes with the call.
- **Left to the contract:** the end of the bets, who wins what, fees, and the minimum balance of a draw.

## Boxes

A draw has one box with the name `beacon_r` and the 8 bytes of its number, from `Fix` to `Draw` or `Drop`. It needs `DrawBalance`, 12,100 microAlgos. The contract chooses the number of a draw, so a caller knows the name of its box. For the tickets of the raffle that is not so: a buyer should name the boxes of several next tickets. **The contract must not use names that begin with `beacon_`**, the constant `Prefix`.

## Even numbers

`Pick` takes 128 bits of a hash of the value and `i` modulo n. No number is preferred by more than 1 in 2^64. Two `i` can give the same number. To draw several different tickets, leave out those that were drawn already.

## Cost

Units of the opcode budget, without those of the beacon itself. The test contract has a method for each function.

| | AVM 13 | AVM 14 |
|---|---:|---:|
| Bytes of the test contract with all functions | 617 | 617 |
| `Fix` | 54 | 70 |
| `Draw` | 117 | 133 |
| `Missed` | 112 | 129 |
| `Renew` | 150 | 166 |
| `Pick` | 125 | 93 |

## Tests

[The tests](../test/beacon_test.go) run on a private node with the rules for AVM 13 and 14. **They use a [stand-in](testdata/standin.go) for the beacon**, which publishes, keeps and forgets rounds like the real one. No draw was made on TestNet or MainNet.

- Random actions on several draws, compared with the expected result after each call, while the beacon works, after it has forgotten a round and after it has stopped. The last round before each limit and the first one after it.
- `Pick` against big integers.
- The raffle to all of its ends. Every account has what it should have to the unit, and the deleted application has nothing.
- [Broken copies](../mutants.sh) of the package and the raffle.

```sh
cd test && go test -run Beacon .
```
