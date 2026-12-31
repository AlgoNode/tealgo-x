# claims · pay later, claim once

A contract that pays many accounts should not send to all of them itself. One that has not opted in to the asset, or cannot hold it, would make the call fail for the others too. So the contract writes down what it owes, and each account fetches its own. The second half of the package remembers which entries of a list are used up, such as those of an airdrop.

**Tested by us, not audited.** The package is not in the standard library, and the changelog of TealGo 0.9 does not cover it.

Somebody bids more, so the earlier bidder can fetch the money at any time:

```go
	claims.Owe(0, highestBidder, highestBid)
```

```go
//tealgo:method
func Take() uint64 {
	amount := claims.Take(0, txn.Sender)
	send.Payment(txn.Sender, amount, 0)
	return amount
}
```

[testdata/airdrop.go](testdata/airdrop.go) is a complete small contract. It gives an asset to a long list of accounts of which only the root of a Merkle tree is stored, and uses all parts of the package.

## Functions

Asset 0 stands for Algos.

| Function | What it does |
|---|---|
| `Owe(asset, who, amount)` | Adds to what the account can take. An amount of 0 changes nothing |
| `Take(asset, who) uint64` | Forgets the whole debt and returns it. The contract sends it after that |
| `Owed(asset, who) uint64` | What the account can take |
| `Total(asset) uint64` | What all accounts together can take |
| `Free(asset) uint64` | What the application holds beyond `Total`, for Algos also beyond its minimum balance of now. 0 if it holds less. [It knows no other debts](#what-is-free) |
| `Once(list, index)` | Uses up an entry of a list |
| `Used(list, index) bool` | Whether it is used up |
| `Forget(list, page)` | Deletes the box of 2,048 entries, so that they can be used again |

| Call | Result |
|---|---|
| `Owe` that brings the total of an asset above 2^64-1 | Fails: more owed than a uint64 can hold |
| `Take` of an account that is owed nothing, or a second time | Fails: nothing is owed |
| `Once` a second time | Fails: claimed already |
| `Forget` of a page without a box | Works |

## Boxes

| Box | Name | Contents | Constant |
|---|---|---|---|
| One for each asset and account with a debt | `claims_o`, asset, account | 8 bytes | `DebtBalance`, 24,900 microAlgos |
| One for each asset with a debt | `claims_t`, asset | 8 bytes | `TotalBalance`, 12,100 |
| One for each 2,048 entries of a list | `claims_d`, list, index / 2,048 | 256 bytes, one bit for each entry | `PageBalance`, 114,500 |

The contract must not use boxes that begin with `claims_`, the constant `Prefix`. A debt has no box any more after `Take`, and a total none when nobody is owed anything.

`Owe` makes boxes, so the application needs Algos for their minimum balance. Either the caller pays, or somebody puts in enough before. `Free(0)` takes the minimum balance into account, but only for the boxes that are there.

## What is free

`Free` knows the debts of this package and nothing else. **Subtract everything else that the contract needs or owes** before somebody gets the rest:

- What other packages owe in the same asset, such as `rewards.Unpaid(pool)`.
- What users keep here: stakes, deposits, the highest bid.
- For Algos, the minimum balance of boxes that do not exist at the moment and will be needed. A debt of Algos makes up to two boxes, `DebtBalance` and `TotalBalance`. [royalty.go](../examples/royalty.go) keeps these back.

A contract that also pays rewards in this asset:

```go
	free := claims.Free(id)
	free -= min(free, rewards.Unpaid(pool))
	send.Asset(id, txn.Sender, free, 0)
```

If members stake the same asset, `rewards.Total(pool)` has to be subtracted too. Without these lines the owner could take the rewards of all members. The [test contract](testdata/together.go) shows both.

## What can go wrong with money

- **`Owe` does not check that the money is there.** Take in the money in the same call, or compare with [what is free](#what-is-free) before. For Algos, `Free(0)` has to cover the two new boxes too.
- **Send only what is free.** Every other way out, such as a withdrawal by the owner, has to stay within `Free` less [everything that `Free` does not know](#what-is-free). Otherwise the last ones find nothing. A new box or asset of the contract takes Algos out too, because it raises the minimum balance.
- **Take first, then send.** `Take` deletes the debt before the contract sends. If the transfer fails, the whole group fails and the debt is still there.
- **A debt has no end.** An account that never comes leaves its money and the balance of its box here for ever. If your rules let a debt expire, the contract has to say so and to take it with `Take(asset, who)` itself.
- **An account that can never receive**, for example because the asset is frozen there, cannot fetch its debt. Let the owner of a debt name another receiver if that matters.
- **An asset with a clawback address** can be taken from the contract. `Free` is then 0, and debts are not covered.
- **`Forget` makes every entry of the page new again.** Use it only when the contract no longer accepts the list, as the airdrop does after its end. A new list needs a new number.
- **`Once` knows no list.** The contract has to prove that the index belongs to the account and the amount. In the airdrop all three are in the leaf of the tree.
- **Left to the contract:** who may call, the transfer, its fee and the balance for the boxes.

In the airdrop anybody can claim for anybody, since the money goes only to the account in the list. `Claim` sends at once and needs an account that holds the asset. `ClaimLater` makes a debt for one that does not, and there the caller pays `DebtBalance` for the box. Otherwise strangers could use up the Algos of the owner. The account gets that back with `Take`. An entry with the amount 0 makes no debt, so `ClaimLater` refuses it.

After the end the owner calls `Close` for the pages that have a box, a few in each call, from any place in the list. The boxes of the application on the ledger show which ones there are.

## Cost

Units of the opcode budget. The test contract has a method for each function.

| | AVM 13 | AVM 14 |
|---|---:|---:|
| Bytes of the test contract with all functions | 807 | 807 |
| `Owe`, first one | 87 | 107 |
| `Owe` | 97 | 117 |
| `Owed` | 51 | 71 |
| `Total` | 44 | 64 |
| `Free` of Algos | 68 | 88 |
| `Take` | 87 | 107 |
| `Take`, last one | 84 | 104 |
| `Once`, first of a page | 86 | 107 |
| `Once` | 86 | 107 |
| `Used` | 73 | 94 |
| `Forget` | 38 | 58 |

## Tests

[The tests](../test/claims_test.go) run on a private node with the rules for AVM 13 and 14:

- Random calls for three assets and four accounts, with amounts up to 2^64-1, and for entries on both sides of a byte and of a page. After each call **every** box, the total against the sum of the debts, and the minimum balance of the application are compared with a model in Go.
- What is free, against the account on the ledger: before the asset is held, with debts below, at and above what is there, and for Algos.
- One asset that `claims` and `rewards` owe together. `Free` counts the rewards as free, and after the subtraction everybody gets what is his.
- The airdrop from the first claim until nothing is left: wrong amounts, accounts, indices and proofs, an amount of 0, second claims, an account that opts in only after the end, pages far away from each other, and the balances of everybody.
- [Broken copies](../mutants.sh) of the package and the airdrop.

```sh
cd test && go test -run Claims .
```
