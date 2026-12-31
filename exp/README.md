# x/exp: experiments of TealGo

**Experimental and unaudited.** This directory holds TealGo packages and studies that are no cryptography. They can change or go away in any version. The changelog of TealGo 0.9 does not cover them. The [curated packages](../README.md) are at the root of this repository. The guides are public on [tealgo.dev](https://tealgo.dev/docs/x/exp/matching/).

## Where a package lives

| Place | What is there | Promise |
|---|---|---|
| `tealgo/<package>` | The [standard library](https://tealgo.dev/docs/stdlib/), inside the compiler | Each change is in the changelog of TealGo |
| `tealgo.dev/x/<package>` | [Curated packages](../README.md), at the root of this repository. We tested them, nobody audited them | None of TealGo |
| `tealgo.dev/x/exp/<package>` | Experiments that are no cryptography, this directory | None, unaudited |
| [CryptoLab](https://tealgo.dev/docs/cryptolab/) | Cryptography, the wallet and its app | None, unaudited |

A package moves up from `x/exp` to `x`, and only from there perhaps into the standard library. Code here may use CryptoLab. CryptoLab never uses code from here.

## Packages

| Package | Guide | Largest measured call in units |
|---|---|---:|
| [matching](matching/matching.go) | [Fractional matching](docs/CL9.md): authorize four orders and execute a fixed sequence of positive fills | 220 |
| [netting](netting/netting.go) | [Circular debt netting](docs/CL10.md): check 3, 4 or 8 debts, with unanimous consent on a triangle | 554 |
| [rewards](rewards/rewards.go) | [Treasury rewards](docs/CL11.md): allocate the complete budget and record one claim for each member | 230 |
| [quota](quota/quota.go) | [Minority challenges](docs/CL12.md): recompute support from a frozen election with three voters | 642 |
| [contingent](contingent/contingent.go) | [Contingent acquisition](docs/CL13.md): bind acceptances and claims to enrolled owners and enforce a fixed window | 224 |
| [reserves](reserves/reserves.go) | [Partially active reserves](docs/CL14.md): trade both ways against a part of a pool, never below its product at the opening | 242 |
| [fairshare](fairshare/fairshare.go) | [Proportional crowdfunding](docs/CL15.md): solve the split, collect signed pledges, then pay projects or refund donors | 647 |

The first six examples use virtual balances. The fairshare campaign moves funds on a private ledger. Check external data, identities and funding separately. Each measured call had a budget of 700 units on AVM 14.

Two studies have no package. [Four-choice governance](fourchoice/README.md) computes a lottery from ranked ballots off chain. [Fair crowdfunding](docs/CROWDFUNDING.md) measures the cost of checking a proposed allocation.

## Use a package

Set `TEALGO_X` to the root of a checkout of this repository. Run these commands in a new directory. Leave the first line out if the directory has a `go.mod`. Keep the license with the source and note the commit that it comes from.

```sh
go mod init example.com/shop
mkdir -p exp
cp -r "$TEALGO_X/exp/netting" "$TEALGO_X/LICENSE" exp/
```

Save this as `triangle.go`.

```go
//tealgo:app
package triangle

import "example.com/shop/exp/netting"

//tealgo:readonly
func Offset(ab, bc, ca uint64) uint64 { return netting.Cycle3(ab, bc, ca) }

//tealgo:clear
func Clear() bool { return true }
```

```sh
tealgo build -avm 14 -o out triangle.go
```

`tealgo get tealgo.dev/x/exp/netting` [does the same](https://tealgo.dev/docs/build/#packages-of-other-repositories) with a fixed version, for those who have access to the repository `tealgo-x`. Then the import is `tealgo.dev/x/exp/netting`.

Each of the seven packages stands alone. The go command can build none of them, nor your contract. If your module has Go code too, hide both [from it](https://tealgo.dev/docs/language/#where-packages-are).

`go get` cannot fetch these paths, because tealgo.dev does not answer for them yet.

## Layout and tests

- `<package>/` has the TealGo source, `testdata/` an example contract for each package.
- The Go package `exp` beside them has the reference of each package for clients, with its test vectors.
- [cmd/fairshare](cmd/fairshare/main.go) solves a split. The tools for the donors of a campaign are [not here](docs/CL15.md#donor-requests-and-wallets).
- [ledger](ledger/support_test.go) is a module of its own, because it needs the Algorand SDK. It runs the examples on a private node. [What it needs](../README.md#tests).

```sh
go test ./exp/...
TEALGO_ALGOD=/absolute/path/to/pinned/algod go -C exp/ledger test -count=1 ./...
```

### Broken copies

[TestLibrary](ledger/library_test.go) calls each exported function on a private node and compares the result, or the text of the refusal, with the reference in `exp`. [mutants.sh](mutants.sh) breaks one function at a time, and TestLibrary must complain about that function by name. Every input check is taken out once, except those that change no result for any input. Comments in the script name these changes and say why.

The script breaks the example contracts in the same way, and then their own ledger tests must complain. The names are those of the Go packages, such as `campaign` for `testdata/fairshare.go`.

All 698 copies are noticed, in eleven minutes with four at a time. In 48 of them a later check or an instruction still refuses the input, so only the text of the refusal differs. The script prints them as "refused by another check".

```sh
TEALGO_ALGOD=/absolute/path/to/pinned/algod TMPDIR=/some/private/dir exp/mutants.sh quota
```
