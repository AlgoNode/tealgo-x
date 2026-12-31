# rewards · divide income by shares

A contract gives accounts shares in a pool. Income that comes in is divided among the shares, at once or evenly over time. Each member takes what it has earned whenever it wants. This fits staking, farms and fees for holders of a position.

**Tested by us, not audited.** The package is not in the standard library, and the changelog of TealGo 0.9 does not cover it.

The two central methods of a farm:

```go
//tealgo:method
func Stake(tokens axfer) {
	guard.AssetTransfer(tokens, txn.Sender, app.Address, staked, tokens.AssetAmount)
	rewards.Add(0, txn.Sender, tokens.AssetAmount)
}

//tealgo:method
//tealgo:allow open-change "each caller gets only what it has earned"
func Claim() uint64 {
	amount := rewards.Take(0, txn.Sender)
	send.Asset(reward, txn.Sender, amount, 0)
	return amount
}
```

[testdata/farm.go](testdata/farm.go) is a complete small farm: an owner puts in rewards over a time, members stake, claim and leave, and at the end the farm is deleted with nothing left in it.

## Functions

`pool` is a number that the contract chooses, such as an asset ID, or 0 for its only pool.

| Function | What it does |
|---|---|
| `Start(pool)` | Makes an empty pool |
| `Add(pool, who, shares)` | Gives shares to a member. They earn from now on |
| `Remove(pool, who, shares)` | Takes shares away. What they have earned stays with the member |
| `Take(pool, who) uint64` | What the member has earned, set to zero. The contract sends it in the same call |
| `Share(pool, amount)` | Divides income among the shares of this moment |
| `Stream(pool, amount, seconds)` | Divides income evenly over the next seconds, together with the rest of a stream that still runs |
| `Stop(pool) uint64` | Ends the stream and returns what nobody has earned yet. The contract sends it back |
| `End(pool) uint64` | Deletes a pool without members and returns what nobody has earned, like `Stop`. The contract sends it back |
| `Claimable(pool, who)`, `Shares(pool, who)`, `Known(pool, who)` | What `Take` would return now, the shares, and whether the member has a box |
| `Total(pool)`, `Unpaid(pool)` | All shares, and all that the pool still owes |

| Call | Result |
|---|---|
| Any function but `Start`, `Shares` and `Known` without `Start` before | Fails: no such pool |
| `Start` twice | Fails: the pool exists |
| `Remove` of more shares than there are, also of an unknown member | Fails: more shares than the member has |
| `Add` beyond 2^64-1 shares in the pool, `Share` or `Stream` beyond 2^64-1 unpaid units | Fails: the shares or the unpaid rewards of the pool exceed 64 bits |
| `Stream` over 0 seconds | Fails: a stream needs a time |
| `End` while a member has shares or rewards | Fails: the pool has members or owes rewards |
| `Take` of an unknown member, or a second time in one round | 0, and nothing changes |
| `Add` and `Remove` of 0 shares | Allowed. An unknown member stays unknown |

## Boxes

The package keeps everything in boxes of the contract and needs no global or local state.

| Box | Name | Bytes | Minimum balance |
|---|---|---:|---:|
| One for each pool | `rewards_p` and 8 bytes of the pool | 88 | `PoolBalance`, 44,500 microAlgos |
| One for each member of a pool | `rewards_m`, the pool and 32 bytes of the account | 40 | `MemberBalance`, 38,100 microAlgos |

**The contract must not use names that begin with `rewards_`**, the constant `Prefix`. Then no box of the contract can be one of these. A pool and a member differ in the letter behind the prefix, two pools in the number. The compiler refuses a second map with the same prefix, but not a `BoxPut` with such a name.

A call needs two box references, for the pool and for the member. The box of a member is made with the first shares and deleted when both shares and earnings are zero. The example takes the minimum balance from a new member and gives it back when the box is gone.

## What can go wrong with money

- **`Share` pays whoever has shares at that moment.** Somebody can join right before the income and leave right after it, in one group. With 1,000 shares in a pool, a sniper who joins with 999,000 takes 9,989 of 10,000 units. With `Stream` the same group earns 0. Use `Stream`, or let new shares wait in the contract. `TestRewardsSniper` makes this attack.
- **Let only an account that the members trust call `Stream` and `Stop`.** A new stream takes in the rest of the old one. One unit over a hundred years makes the rest slow, one unit over a second pays it all to the members of that second.
- **Nobody there.** A stream stands still while nobody has shares, and ends that much later. Income of `Share` waits, and all of it goes to the first member who joins, even with one share. Look at `Total` first if that is not wanted.
- **Count what arrives, not what is there.** Pass on the amount of a checked transfer. If stake and reward are the same asset, the contract holds both, so its balance is no income. It owes `Unpaid(pool)` besides all stakes.
- **A reward asset that can be frozen or taken back** can make `Take` and the transfer fail. Let members remove shares and claim in two methods, as the example does. Then they get their stake in any case. If units are clawed back from the contract, the last members get nothing, and this package cannot know it.
- **The package checks no caller.** The contract decides who can act for `who`. If others may call `Take` for a member, the contract still has to send the amount to the member.
- **Left to the contract:** transfers and their checks, fees, locks, minimum balance and events.

## Rounding

Rewards per share have 64 bits behind the point. Every remainder is kept: that of a division in the pool, and the fraction of a unit with its member. So this holds exactly after every call:

```text
paid in = taken + earned by members + not yet divided
```

- Members can never take more than was paid in.
- A result is rounded down, so a member can see one unit less than its exact part. That unit comes with later income. 3 units for three equal members are at first 0 for each, because 1/3 has no end in binary.
- It does not matter how often somebody calls. What a stream has paid out depends on the time only, and a member who claims every second gets the same as one who claims once, apart from one unit.
- Each division moves less than `Total / 2^64` units between members. With fewer than 2^50 shares that is less than a unit after 16,000 divisions.
- A member who leaves gives the fraction of its last unit back to the pool. When the last ones leave, these fractions can come together to a whole unit that nobody has earned, also in a pool that never had a stream.
- **Nothing is stuck.** When all members have left and claimed, `End` works. It returns that unit, the rest of a stream and income that waits for a first member. A `Stop` before it is not needed. An account that never claims keeps its earnings, its box and with them the pool, for ever. If that must not be, give the contract a method that removes and pays such a member.
- Shares and amounts work up to 2^64-1. The sum of rewards per share wraps around at 2^128 without harm, because no member can earn 2^64 units before the pool owes them.

The accumulator is a well-known technique, for example in [Orange](https://github.com/grzracz/Orange) (MIT). This code is our own.

## Cost

Units of the opcode budget while a stream runs, of 700 for one call. A farm call includes its transfers. The test contract has a method for each function.

| | AVM 13 | AVM 14 |
|---|---:|---:|
| Bytes of the test contract with all functions | 1348 | 1348 |
| `Start` | 34 | 62 |
| `Add`, new member | 331 | 375 |
| `Add` | 335 | 379 |
| `Take` | 326 | 370 |
| `Remove` | 333 | 377 |
| `Share` | 204 | 241 |
| `Stream` | 228 | 274 |
| `Claimable` | 279 | 318 |
| `Take`, last action of a member | 347 | 397 |
| `Stop` | 212 | 255 |
| `End` | 78 | 106 |
| Bytes of the example farm | 1655 | 1655 |
| Farm: `Fund` | 175 | 209 |
| Farm: `Stake`, new member | 321 | 353 |
| Farm: `Stake` | 441 | 473 |
| Farm: `Claim` | 373 | 405 |
| Farm: `Unstake` | 370 | 402 |

## Tests

[The tests](../test) run on a private node with the rules for AVM 13 and 14:

- Random sequences of all actions, with small numbers and with shares, amounts and times up to 64 bits. After each step the stored bytes are compared with a [model in Go](../test/rewards_model.go) that credits every member at every division with exact numbers. The model checks the equation above and the distance to the exact fractions.
- Written results for the limits: one share next to 2^64-2, income of 2^64-1 again and again, 2^32 seconds without a call.
- Two pools with the same members and income, one of them with many more calls.
- The example with real assets, also with one asset for stake and reward. After each step the farm holds exactly what it owes, and at the end nothing.
- [Broken copies](../mutants.sh) of the package, each with one change. The tests notice all of them.

```sh
cd test && go test -run Rewards .
```
