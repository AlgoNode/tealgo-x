# tealgo-x

Packages for [TealGo](https://tealgo.dev/) contracts that are not in its standard library.

**Tested by us, not audited.** The changelog of TealGo 0.9 does not cover this repository. A package can change, and you get a change only if you ask for another version.

There are two kinds, and they are not equally far:

| | Curated packages | Experiments |
|---|---|---|
| Where | The folders at the root | Everything in [exp](exp/README.md) |
| Import path | `tealgo.dev/x/<package>` | `tealgo.dev/x/exp/<package>` |
| Meant for | Contracts, after your own review | Study. Use invented accounts on a private network |
| Changes | Each one is in the [changelog](CHANGELOG.md) | At any time. An experiment can also go away |

## Curated packages

| Package | For |
|---|---|
| [rewards](rewards/README.md) | Income divided by shares, at once or over time: staking, farms, fees |
| [beacon](beacon/README.md) | Random values of a round that was fixed before, from a beacon of ARC-21 |
| [upgrade](upgrade/README.md) | Updates only to a program that was announced some time before |
| [claims](claims/README.md) | Money that accounts fetch themselves, and lists of which each entry counts once |
| [ratelimit](ratelimit/README.md) | Only so much can leave a contract in a time |

Each page says what can go wrong with money and what is left to your contract. No package checks who calls, and none moves money.

[Two complete contracts](examples/README.md) show an auction and royalties for NFTs. They are examples to copy and not packages.

## Experiments

**Experimental and unaudited, not for real money.** [exp](exp/README.md) has matching, netting, rewards, quota, contingent, reserves and fairshare, and two studies. `exp/rewards` is not the package `rewards` above.

## Use a package

You need the [compiler](https://github.com/AlgoNode/tealgo) 0.9.0 or newer, git and access to this repository. Run these commands in a new directory. Leave the first line out if the directory has a `go.mod`.

```sh
echo 'module example.com/shop' >go.mod
tealgo get tealgo.dev/x/ratelimit
```

Save this as `treasury.go`.

```go
//tealgo:app
package treasury

import (
	"tealgo.dev/x/ratelimit"
	"tealgo/ledger"
	"tealgo/send"
)

var owner = Global[address]("owner")

//tealgo:create
func Create() { owner = txn.Sender }

// Withdraw sends the owner 10 Algos at once, and then what the limit of 10 Algos
// in a day sets free again.
//
//tealgo:method
func Withdraw(amount uint64) {
	Assert(txn.Sender == owner, "only the owner")
	ratelimit.Use("out", amount, 10_000_000, ledger.Day)
	send.Payment(owner, amount, 0)
}

//tealgo:clear
func Clear() bool { return true }
```

```sh
tealgo build -avm 13 -o out treasury.go
```

- `tealgo get` copies the package with its license into the directory `_tealgo` and writes the version and a digest to `tealgo.sum`. Commit both. A build needs no network and fails if a copy has changed. [All about it](https://tealgo.dev/docs/build/#packages-of-other-repositories).
- Without a version you get the latest one. `tealgo.dev/x/ratelimit@v0.1.0` is a fixed one. All packages of this repository have the same version.
- From a checkout: `tealgo get -from tealgo.dev/x=DIRECTORY tealgo.dev/x/ratelimit`. It reads the tags of the checkout, not files without a commit.
- `go get tealgo.dev/x` is only for the [Go helpers of exp](exp/README.md) and makes no copy for a contract. As long as you need a login for the repository, first run `export GOPRIVATE='tealgo.dev/*'`.
- An example of this repository builds in your module as it is, once you have the packages that it imports.
- The go command cannot build your contract. If your module has Go code too, [hide the contract from it](https://tealgo.dev/docs/language/#where-packages-are).

AVM 13 runs on MainNet and TestNet today. The experiments were measured only for AVM 14, which no public network runs yet.

## Tests

Only the tests need a checkout of the compiler. It must be beside this one, in a directory with the name `tealgo`. They also need Go 1.27, and run the programs on a private node.

```sh
eval "$(../tealgo/tealtest/node.sh)"   # gets the node, sets TEALGO_ALGOD
go test ./...                          # the helpers for clients and the licenses, without a node
go -C test test ./...                  # the curated packages
go -C exp/ledger test ./...            # the experiments
```

[mutants.sh](mutants.sh) and [exp/mutants.sh](exp/mutants.sh) break one function at a time and check that the tests notice. Name a package to try only that one:

```sh
TMPDIR="$(mktemp -d)" ./mutants.sh ratelimit
```

[AGENTS.md](AGENTS.md) is for coding agents.

## License

[MIT](LICENSE), for every file. [LICENSES.tsv](LICENSES.tsv) also names the license of each Go module that the tests link.

Checked with compiler 0.9.0 and language 0.9.
