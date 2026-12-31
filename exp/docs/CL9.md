# CL9 · Fractional matching

Choose a whole-lot fill when two compatible orders meet. The rule holds some
capacity back for future matches. This [x/exp](../README.md) experiment
is unaudited and outside the TealGo 0.9 standard library.

## Compare two policies

Give A, B, X and Y 100 lots each. Process these pairs in order, debiting
both endpoints after each fill. Each policy starts with fresh balances.

| Pair | Greedy fill | Fractional fill |
|---|---:|---:|
| A and X | 100 | 75 |
| A and Y | 0 | 25 |
| B and X | 0 | 25 |
| Total | 100 | 125 |

If only A and X ever meet, the fractional policy leaves 25 lots unused on
each side. Use the same lot size and positive starting capacity `c` for every
endpoint. With remaining amounts `a` and `b`, the result is
`min(a, b, floor(max(0, 2*(a+b)-c)/4))`.

**The 25 lots are held back from an order, not from a person.** In the table
B could be A under another name. With both orders that trader takes 75 lots
and then 25, all that X has. The rule holds something back only if each trader
has one order or one shared capacity, so the market has to check who is
behind an order.

This adapts [David Wajc’s fractional online matching rule](https://arxiv.org/html/2608.23350v1)
to integer lots. The proof for divisible capacity does not establish a
competitive guarantee after rounding. For example, two fresh orders of
one lot each produce a zero fill.

## On-chain package

Follow the [package setup](../README.md#use-a-package) for `matching`.
It only depends on the bundled `tealgo/math`. For a module named
`example.com/shop`, use `import "example.com/shop/exp/matching"`.
The [example application](../testdata/matching.go) uses
the checkout’s own module path.

| TealGo signature | Purpose |
|---|---|
| `matching.Fractional(a, b, capacity uint64) uint64` | Round the fractional fill down. Reject zero capacity or a balance above capacity. [Example](../testdata/matching.go#L21) |
| `matching.Greedy(a, b uint64) uint64` | Take the smaller balance. [Example](../testdata/matching.go#L16) |
| `matching.Residual(a, b, fill uint64) (uint64, uint64)` | Debit both balances. Reject overfills. [Example](../testdata/matching.go#L31) |
| `matching.Verify(a, b, capacity, fill uint64) bool` | Require a positive fill equal to the exact rounded quote. [Example](../testdata/matching.go#L26) |

For a proposed fill, call `Verify` before `Residual`. A smaller fill may be
feasible without matching the policy. A quote can be zero. `Verify`
rejects that case so it cannot count as a trade.

## Execute a fixed schedule

The creator calls `schedule(A, B, X, Y, 4)` once with four distinct nonzero
addresses and a common capacity of at least two lots. Each owner calls
`authorize(slot)` for their own index, numbered 0–3 in that order. After
all four consent, anyone can call `execute(0)`, `execute(1)`, `execute(2)`
for A–X, A–Y, B–X. The three fills are 3, 1 and 1. Each call updates both
remaining balances and consumes the sequence number. Skipping and replay fail.

The schedule uses one fixed price and lot size with virtual balances. Owners
must inspect the app and terms before authorizing. Choosing a different
priority can change volume. Enforce the agreed priority and asset transfers
atomically in a funded market.

## Off-chain Go helpers

The [Go reference](../matching.go) evaluates the formula with
arbitrary-precision integers. The contract subtracts the rounded-up half
capacity before averaging, so it can handle the full uint64 range.

| Go signature | Purpose |
|---|---|
| `exp.MatchFractional(a, b, capacity uint64) (uint64, bool)` | Quote a fill. The flag distinguishes a valid zero from invalid capacity. [Example](../matching_test.go#L17) |
| `exp.MatchGreedy(a, b uint64) uint64` | Compute an immediate fill. [Example](../matching_test.go#L80) |
| `exp.MatchResidual(a, b, fill uint64) (uint64, uint64, bool)` | Compute both remainders. The flag is false for an overfill. [Example](../matching_test.go#L28) |
| `exp.MatchVerify(a, b, capacity, fill uint64) bool` | Reject zero fills and require an exact fractional quote. [Example](../matching_test.go#L18) |

## AVM 14 checks

The [signed test](../ledger/matching_test.go) checks the
example, invalid inputs, odd capacities and uint64 boundaries. With
capacity 5, balances 2 and 2 give zero, while 2 and 3 give one.
The [Go vectors](../matching_test.go) also cover every pair
of balances for capacities 1 through 48.

The example uses a 912-byte approval program. Each signed method call
had a budget of 700 units and a fee of 1,000 microAlgos. Measured values
are maxima among the tested successful calls.

| ABI method | Static bound | Measured units |
|---|---:|---:|
| create | 19 | 19 |
| greedy | 51 | 51 |
| fractional | 104 | 104 |
| verify | 137 | 137 |
| residual | 74 | 74 |
| schedule | 145 | 145 |
| authorize | 98 | 98 |
| execute | 229 | 220 |

Run these checks in the checkout with the private AVM 14 node configured.

```sh
tealgo build -avm 14 -o out/matching exp/testdata/matching.go
go test ./exp -run '^TestMatching' -count=1
go -C exp/ledger test -run '^TestMatching$' -count=1 -v
```
