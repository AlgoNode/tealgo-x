# Four-choice governance in Go

Choose **one** proposal by lottery. Each voter reports their four favorite
proposals in order, or all proposals if there are fewer than four. The Go
example finds the probabilities that minimize the largest possible loss
in average voter satisfaction, given only those rankings.

This is an experimental, unaudited, off-chain [x/exp](../README.md)
example. It computes a distribution. It does not collect votes, draw a
winner or send transactions. It is outside the specification and
golden examples.

## Run the six-candidate election

From the repository root, run these commands with Go.

```sh
cd exp/fourchoice
go run . < testdata/six.csv
go test .
```

The first CSV row names every candidate, including candidates nobody
ranked. Each remaining row gives the number of voters with that ranking,
then their choices from best to worst.

```text
A,B,C,D,E,F
1,A,B,E,F
1,B,C,E,F
1,C,D,E,F
1,D,A,E,F
```

Each of A, B, C and D wins with probability 1/4. The method assigns E
and F zero probability despite everyone ranking them third and fourth.
The worst-case loss is 11/40, or 0.275 on a one-unit utility scale.
This value measures a possible gap in average utility. It is separate
from the probability of electing any individual candidate.

## Compare the fixtures

Use the same command with any of these files in `testdata`.
Probabilities follow the candidate order in the header.

| File | Voters | Winner probabilities | Worst-case loss |
|---|---:|---|---:|
| `ten.csv` | 10 | (8, 8, 7) / 23 | 32/115 |
| `six.csv` | 4 | (1, 1, 1, 1, 0, 0) / 4 | 11/40 |
| `uneven.csv` | 10 | (53, 38, 0, 9, 0, 0) / 100 | 47/200 |

The first two fixtures reproduce the examples in sections 1.1 and 6
of [Four ranks suffice for optimal additive distortion](https://arxiv.org/html/2612.27412v2).
The last fixture separates the two output columns. Its `rival` weights
are (5, 4, 0, 11, 0, 0) / 20. They certify the lower bound on loss.
Use only the `winner` column for a lottery.

## How rankings bound the loss

Every voter has the same weight. Assume each voter's utilities are
nonnegative, total at most one, and follow the reported order. Equal
utilities are allowed. Unreported names may occur in any order below
the reported names.

For each possible rival A and winner B, compute a matrix entry `M[A,B]`
by averaging the following contributions over voters.

- If A is listed at rank `r` and B ranks lower or is omitted, add `1/r`.
  A voter could give the top `r` names equal utility and everyone else zero.
- If A and B are distinct and both omitted, add `1/5`. A could be fifth
  and B could be sixth. Assuming the omitted candidates tie loses this case.
- Otherwise add zero, including when A and B are the same.

For winner probabilities `p`, the largest entry of `M p` is the worst
possible gap between the best proposal's average utility and the
lottery's expected average utility. The [Go solver](game.go) uses the
paper's four-rank rule with exact fractions. It minimizes that gap and
checks the result independently of the pivot steps. For loss `t` and
rival weights `q`, both vectors must be nonnegative and sum to one.
Every entry of `M p` must be at most `t`, and every entry of `qᵀ M`
must be at least `t`. Together these inequalities prove that no lottery
can do better for the same ballots.

## Limits and failure cases

The [reader](main.go) accepts 1 to 16 distinct candidate identifiers of
1 to 32 ASCII letters, digits, underscores or hyphens. Give exactly
`min(4, candidate count)` distinct known names per row. Use positive
whole counts totaling at most one million voters. The input limit is
1 MiB. The [tests](main_test.go) cover malformed ballots, ties in vote
counts, omissions and incorrect certificates.

The dense matrix takes quadratic space in the number of candidates.
The example limits the exact simplex calculation to 4,096 iterations
and returns an error if it cannot certify an answer. Candidate order
breaks pivot ties reproducibly. Keep that order fixed across recounts.

The four-rank worst-case result does not imply that truncating any
particular election preserves its full-ranking result. The model also
gives no guarantee of truthful reporting or voter eligibility. A real
vote would need an agreed roster, fixed ballot snapshot, auditable
randomness and a rule for sampling exact probabilities.
