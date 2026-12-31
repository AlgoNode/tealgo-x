package exp

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
)

func ExampleFairSharePlan_Solve() {
	terms := FairSharePlan{
		Contributions: [3]uint64{3, 2, 1},
		Values:        [3][3]uint64{{0, 0, 10}, {2, 0, 0}, {0, 1, 0}},
	}
	plan, err := terms.Solve()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(plan.Spending, plan.Fair())

	terms.Contributions = [3]uint64{1, 1, 1}
	terms.Values = [3][3]uint64{{1, 0, 0}, {0, 1, 0}, {1, 1, 0}}
	_, err = terms.Solve()
	fmt.Println(errors.Is(err, ErrFairShareInfeasible))
	// Output:
	// [2 1 3] true
	// true
}

// Enumerate even after the first fair plan so ties exercise the selection rule.
func checkFairShareSolver(t *testing.T, terms FairSharePlan) int {
	t.Helper()
	b := terms.Contributions
	total := b[0] + b[1] + b[2]
	var first FairSharePlan
	count := 0
	q := terms
	for x := uint64(0); x <= total; x++ {
		for y := uint64(0); y <= total-x; y++ {
			q.Spending = [3]uint64{x, y, total - x - y}
			if q.Fair() {
				if count == 0 {
					first = q
				}
				count++
			}
		}
	}
	got, err := terms.Solve()
	if got != first || (count == 0 && !errors.Is(err, ErrFairShareInfeasible)) || (count != 0 && err != nil) {
		t.Fatalf("Solve(%+v) = %+v, %v, want first of %d solutions: %+v", terms, got, err, count, first)
	}
	return count
}

func TestFairShareSolveExhaustive(t *testing.T) {
	var profiles, impossible, ties, plans int
	for mask := range 8 {
		for code := range 7 * 7 * 7 {
			var p FairSharePlan
			digits := code
			for i := range 3 {
				p.Contributions[i] = 1 + uint64((mask>>i)&1)
				row := digits%7 + 1
				digits /= 7
				for j := range 3 {
					p.Values[i][j] = uint64((row >> j) & 1)
				}
			}
			n := checkFairShareSolver(t, p)
			profiles++
			plans += n
			if n == 0 {
				impossible++
			}
			if n > 1 {
				ties++
			}
		}
	}
	if profiles != 2744 || impossible != 540 || ties != 356 || plans != 3512 {
		t.Fatalf("%d campaigns, %d infeasible, %d ties, %d fair splits", profiles, impossible, ties, plans)
	}
}

func TestFairShareSolveMixedValues(t *testing.T) {
	rng := rand.New(rand.NewPCG(15, 14))
	for range 500 {
		var p FairSharePlan
		for i := range 3 {
			p.Contributions[i] = 1 + rng.Uint64N(8)
			for j := range 3 {
				p.Values[i][j] = rng.Uint64N(11)
			}
		}
		checkFairShareSolver(t, p)
	}
}

func TestFairShareSolveBounds(t *testing.T) {
	type vector = [3]uint64
	type matrix = [3]vector
	disjoint := matrix{{10, 0, 0}, {0, 10, 0}, {0, 0, 10}}
	for _, tc := range []struct {
		name   string
		b      vector
		values matrix
		want   vector
		err    error
	}{
		{"zero contribution", vector{1, 0, 1}, disjoint, vector{}, ErrFairShareInvalid},
		{"overflow", vector{1, 1, ^uint64(0)}, disjoint, vector{}, ErrFairShareInvalid},
		{"over budget", vector{1, 2, 9998}, disjoint, vector{}, ErrFairShareInvalid},
		{"rating", vector{1, 1, 1}, matrix{{}, {}, {0, 0, 11}}, vector{}, ErrFairShareInvalid},
		{"no utility", vector{1, 1, 1}, matrix{{1, 1, 1}, {}, {1, 0, 0}}, vector{}, ErrFairShareInfeasible},
		{"fractional only", vector{1, 2, 9997}, matrix{{1, 0, 0}, {0, 1, 0}, {1, 1, 0}}, vector{}, ErrFairShareInfeasible},
		{"max scores", vector{1, 1, 9998}, matrix{{10, 10, 10}, {10, 10, 10}, {10, 10, 10}}, vector{0, 0, 10000}, nil},
		{"last X", vector{1, 1, 9998}, matrix{{10, 9, 9}, {10, 0, 9}, {10, 9, 1}}, vector{10000, 0, 0}, nil},
		{"interior", vector{9998, 1, 1}, disjoint, vector{9998, 1, 1}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terms := FairSharePlan{Contributions: tc.b, Values: tc.values, Spending: vector{^uint64(0), 0, 1}}
			before := terms
			got, err := terms.Solve()
			want := FairSharePlan{}
			if tc.err == nil {
				want = terms
				want.Spending = tc.want
				if !got.Fair() {
					t.Fatal("unfair result", got)
				}
			}
			if terms != before || got != want || !errors.Is(err, tc.err) {
				t.Fatalf("got %+v, %v, want %+v, %v", got, err, want, tc.err)
			}
		})
	}
}
