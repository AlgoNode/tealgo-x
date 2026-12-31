# Proportionally fair crowdfunding on AVM 14

**Recommendation — try a small exact verifier.** Start with three
donors and three projects. A signed check took 305 of 700 units,
leaving 395 for other logic. Four donors and four projects took 503
units with a lower funding cap. These numbers cover the arithmetic
and input checks only. This [x/exp](../README.md) study is
unaudited and adds a test benchmark. The [CL15 campaign](CL15.md) now implements the exact
three-donor case and measures payment and refund calls separately.

## What the verifier can establish

Suppose donors pool funds to buy divisible public goods. Every donor
benefits from every funded project according to their own fixed rates.
There are no project minimums, spending caps, fees, refunds or private
shares. A donor values the second unit of spending just as much as the
first. Projects with thresholds or diminishing returns need a different
model.

For `n` donors and `m` projects, let `b[i]` be a positive contribution,
`B` their sum, `v[i,j]` a nonnegative value per spending unit and `x[j]`
a proposed nonnegative spend. Require the spends to sum to `B`.

```text
U[i]     = sum over j of v[i,j] * x[j]             (must be positive)
score[j] = sum over i of b[i] * v[i,j] / U[i]
```

**Exact test** — every score must be at most one. For any alternative
spending plan `y` with the same budget, the weighted average of the
utility ratios `U_i(y) / U_i(x)`, using weights `b[i] / B`, equals
the average of the project scores with weights `y[j] / B`. Spending
everything on the highest-scoring project attains the maximum. This
is why checking each project suffices, including projects allocated zero.

Under these assumptions the test certifies weighted proportional fairness
and optimality for the continuous objective `sum b[i] * log(U[i])`.
The scores are its marginal values. Their spend-weighted average is
one, so every funded project must score exactly one at an exact solution.

The exact test also rules out a coalition that uses its own contributions
to make every member at least as well off and one strictly better.
Such a plan would make the sum of contribution-weighted utility ratios
over the coalition exceed its budget. The project score bound limits that
sum even over **all** donors to the amount spent.

The [Peters and Shah preprint](https://hexagonmath.org/pdf/2612.08647v1)
distinguishes computing a rational core allocation from deciding core
membership for an arbitrary proposal. Its construction can achieve
additional guarantees. The score check alone is a sufficient test for
the core when every score is at most one. Failure of proportional fairness by itself
does not establish that a coalition can block the proposal.

## Split the work

1. **Off chain**, agree on donors, project order, contributions and
   valuations. For three donors and three projects, run the
   [CL15 integer solver](CL15.md#check-feasibility-before-opening)
   before opening. In other dimensions, check any candidate on its
   actual settlement units. A rounded solution can fail.
2. **On chain**, an application must authenticate the fixed inputs
   and check all lengths, ranges, totals, utilities and scores. Recompute
   the denominators from the proposed spends. Never accept scores from
   the optimizer as evidence.
3. **Before settlement**, bind recipient addresses, asset, round,
   available escrow and the verified allocation to a single execution.
   Define a timeout and refund path if nobody finds a passing allocation.
   The measurements below exclude these steps and snapshot authentication.

Even small instances can have **no exact integer solution**. Take three
equal one-unit donors with value rows `(1,0)`, `(0,1)` and `(1,1)`.
The continuous solution splits three units equally. Rounding to `(1,2)`
gives the first project a score of `1 + 1/3`. The reverse split fails
symmetrically, and spending everything on one project leaves a donor
with zero utility. Exact continuous optima can even be irrational.
A finer unit helps in some cases without ensuring a solution.

## Integer arithmetic and rounding

The benchmark uses one byte string of big-endian unsigned 64-bit words.
It holds contributions, spends and the donor-major value matrix in that
order. Each shape fixes the dimensions at compile time. The length is
`8 * (n + m + n*m)` bytes before ABI framing. Each contribution and
spend is at most 10,000, each value is between 0 and 10, and the total
budget is at most 10,000 except where noted below.

**Exact variant.** Multiply through by the product of the positive
utilities. For each project compare the following integers.

```text
sum over i of (b[i] * v[i,j] * product of U[k] for k != i)
    <= product of all U[k]
```

Both sides are at most `(10 * B)^n` because the contributions sum to
`B`. For at most three donors this is at most 10¹⁵. For four donors the benchmark uses
the tighter cap `B <= 5000`, giving at most 6.25 × 10¹⁸. All intermediate
products fit in uint64 under these bounds. The probe omits the exact
variant above four donors. The unrolled products take `O(n²m)` operations.
Precomputing the product excluding each donor could reduce this to
`O(nm)` using prefix and suffix products.

**Rounded variant.** Set `S = 1000000`. For each project sum
`floor((b[i] * v[i,j] * S + U[i] - 1) / U[i])` over donors. Accept
when every sum is at most `S + n - 1`. The largest numerator is at most
100,000,099,999. This version takes `O(nm)` operations and keeps the
10,000-unit cap for all measured shapes.

Rounding each term up adds less than one scaled unit per donor. Thus
an exact solution always passes, and acceptance bounds every true score
by `1 + (n-1)/S`. Requiring a sum at most `S` would wrongly reject
three equal thirds, whose ceilings sum to 1,000,002. The relaxed test
cannot certify exact fairness or exact core membership.

For a measured difference, use contributions `(1,1,9998)`, spends
`(10000,0,0)` and value rows `(9,10,9)`, `(10,9,10)`, `(1,1,1)`.
The second score is `1 + 1/900000`. Its ceiling sum is 1,000,002.
The exact variant rejects and the rounded variant accepts. This
tolerance covers score arithmetic. It gives no general bound on how
much rounding a continuous spending plan will change utility.

## Signed AVM 14 measurements

The [research benchmark](../ledger/funding_test.go) builds
temporary fixed-size programs and uses a private reference node.
Each cell gives **consumed units / available units** and the approval
program size in bytes. Inputs give each donor one unit, value every
project at one and spend the pool on the first project. Increasing the
last donor's value for the last project to two forces a late rejection
at the same measured cost.

| Donors × projects | Exact | Rounded |
|---|---:|---:|
| 2 × 2 | 171 / 700 · 311 B | 191 / 700 · 341 B |
| 2 × 3 | 218 / 700 · 391 B | 250 / 700 · 436 B |
| 3 × 3 | 305 / 700 · 520 B | 335 / 700 · 556 B |
| 3 × 4 | 376 / 700 · 640 B | 418 / 700 · 689 B |
| 4 × 4 | 503 / 700 · 835 B | 527 / 700 · 847 B |
| 4 × 5 | 602 / 700 · 998 B | 634 / 700 · 1,015 B |
| 5 × 5 | Outside exact bounds | 786 / 1,400 · 1,208 B |
| 6 × 6 | Outside exact bounds | 1,074 / 1,400 · 1,639 B |

The last two shapes exhausted a single call in simulation. Their
measurements include a second signed app call that supplies pooled
budget. The test pays 1,000 microAlgos per call, simulates without
budget overrides and executes the successful groups. A false result
is a successful call returning false. A settlement contract would need
to enforce the result before moving funds.

## Reproduce the study

From the repository root with `TEALGO_ALGOD` set to the pinned reference
node, run the following command.

```sh
go -C exp/ledger test -count=1 -v -run '^TestFundingCost$' .
```

Tests include malformed lengths, invalid amounts, zero utility, a
budget boundary, unequal contributions and the rounding discrepancy.
Costs are observations for this compiler and these calls. The tests
make no claim about a complete application, larger populations or
strategic reporting. See the [signed campaign measurements](CL15.md#signed-avm-14-costs)
for the costs of authenticating the proposal and settling it on a
private ledger.
