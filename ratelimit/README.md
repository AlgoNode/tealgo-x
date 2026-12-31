# ratelimit · only so much in a time

A limit on what can leave a contract in a day does not prevent a mistake or a stolen key. It makes sure that most of the money is still there when somebody notices. The package counts what passes, for the whole contract, for each asset or for each user, and refuses what is over the limit.

**Tested by us, not audited.** The package is not in the standard library, and the changelog of TealGo 0.9 does not cover it.

```go
//tealgo:method
func Withdraw(amount uint64) {
	access.Running()
	Assert(amount <= balances[txn.Sender], "more than there is")
	ratelimit.Use("out", amount, daily, ledger.Day)
	balances[txn.Sender] -= amount
	send.Asset(held, txn.Sender, amount, 0)
}
```

[testdata/bank.go](testdata/bank.go) is a complete small contract: users keep an asset there, and all of them together can take out a fixed amount in a day.

## The limit

What was used flows off evenly: with 1,000 in a day, 500 are free again after half a day. After a whole day without use all of it is free.

There is no hour at which a new day begins. With such an hour somebody could take 1,000 just before and 1,000 just after it. Here it is 1,000 at once, and then only what flows off. So **in any time of one period at most twice the limit can pass**: what is free at its begin and what flows off in it. In a longer time it is the limit once, and once more for each period. Choose the limit with that in mind.

## Functions

| Function | What it does |
|---|---|
| `Use(key, amount, capacity, seconds)` | Counts the amount. Fails if it is more than `Left` |
| `Left(key, capacity, seconds) uint64` | What can pass now |
| `Drop(key, capacity, seconds)` | Deletes the box of a key when nothing is used any more. Changes nothing else, so everybody may do it |
| `Reset(key)` | Makes the whole limit free at once. Only for callers who may lift it |

| Call | Result |
|---|---|
| `Use` of more than `Left` | Fails: over the limit |
| `Use` of 0 | Works |
| `Use`, `Left` or `Drop` with 0 seconds | Fails: the limit needs a time |
| `Drop` while something is used | Fails: a part of the limit is used |
| `Drop` or `Reset` of a key without a box | Works |
| A capacity of 0 | Nothing can pass. What is used stays used, and `Drop` waits for it |
| Two calls in the same block | The second one finds what the first one left |

The capacity and the time are arguments and not stored. So the contract can keep them in its state, take constants, or have another limit for each user. If they change, what is used stays used and flows off at the new rate. After a lower limit nothing can pass until enough has flowed off, or until nothing passed for one whole time: then all of the new limit is free.

## Boxes

One box for each key: `ratelimit_b`, two bytes with the length of the key, and the key. It has 24 bytes. The contract must not use boxes that begin with `ratelimit_`, the constant `Prefix`. The key can have up to 51 bytes.

The box adds `BucketBalance`, and 400 microAlgos for each byte of the key, to the minimum balance of the application. If each user has a limit, let the user pay for the box.

## What can go wrong with money

- **All share one limit.** With one key for the whole contract, one user can use it up each day and the others wait. He needs no more money than the limit for that, because he can put it in again. A limit for each user does not have that problem, but does not help against a thief with many accounts. Consider both together, or a fee.
- **A limit for each user is worth nothing if accounts are free.** Anybody can make a new account with a new limit. It has to be bound to a deposit or something else that costs.
- **A common limit and announced updates do not go together as they are.** With the package [upgrade](../upgrade/README.md) users must be able to leave before an update. If the limit holds in that time, a thief with the key of the owner uses it up until his update comes. [Here is the way out](../upgrade/README.md#together-with-a-limit), and what it costs.
- **Each way out needs the call.** The limit does not see other methods that send, an update of the program, or a rekeyed account.
- **The limit is in units and not in value.** Use one key for each asset.
- **An amount above the capacity can never pass** in one call. Users have to split it, and the interface should show `Left`.
- **Rounding** never lets more pass. Each `Use` keeps back less than 2^-64 of a unit, and `Left` gives whole units.
- **Left to the contract:** who may call, who may change the limit, and the pause.

## Cost

Units of the opcode budget. The test contract has a method for each function.

| | AVM 13 | AVM 14 |
|---|---:|---:|
| Bytes of the test contract with all functions | 582 | 582 |
| `Use`, first one | 237 | 215 |
| `Use` | 227 | 205 |
| `Left` | 203 | 180 |
| `Drop` | 123 | 134 |
| `Reset` | 36 | 46 |

## Tests

[The tests](../test/ratelimit_test.go) run on a private node with the rules for AVM 13 and 14:

- Random uses of eight limits against a model in Go with big numbers, among them capacities and times of 2^64-1 and limits where less than a unit flows off in a second. After each call the result, what is left and the box are compared.
- After each use the model checks every span of time so far: no more passed than the capacity and what flows off in that span. It also compares with the exact fractions: the rounding keeps back less than one unit.
- The bank with two users: the limit holds for both together, and both get everything out in the end.
- [Broken copies](../mutants.sh) of the package and the bank.

```sh
cd test && go test -run Ratelimit .
```
