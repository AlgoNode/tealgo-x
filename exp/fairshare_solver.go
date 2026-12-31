package exp

import "sort"

// Solve returns the lexicographically smallest fair (X, Y, Z) spending
// vector with the given contributions and values. It ignores p.Spending.
// On error it returns a zero plan. Use errors.Is with ErrFairShareInvalid
// or ErrFairShareInfeasible to distinguish invalid inputs from no solution.
func (p FairSharePlan) Solve() (FairSharePlan, error) {
	budget, err := p.budget()
	if err != nil {
		return FairSharePlan{}, err
	}
	for _, row := range p.Values {
		if row == [3]uint64{} {
			return FairSharePlan{}, ErrFairShareInfeasible
		}
	}

	// Spending-weighted scores sum to the budget, so every funded project
	// must score exactly one. With X fixed and Z = rest-Y, the derivative
	// of score(Y)-score(Z) is -sum b_i*(v_iY-v_iZ)^2/u_i^2. The difference
	// decreases strictly unless the columns are identical, when Y=0 suffices.
	for x := uint64(0); x <= budget; x++ {
		rest := budget - x
		y := uint64(sort.Search(int(rest), func(j int) bool {
			p.Spending = [3]uint64{x, uint64(j), rest - uint64(j)}
			n, d := p.projectScores()
			// Here Z is positive. Zero utility either disappears as Y
			// increases from zero, or rules out this entire slice.
			return d != 0 && n[1] <= n[2]
		}))
		// An interior solution needs equality. At Y=0 or Z=0 the
		// unfunded side may score less. Search returns rest if no
		// crossing occurs, so this also covers X taking the full budget.
		p.Spending = [3]uint64{x, y, rest - y}
		n, d := p.projectScores()
		if d != 0 && n[0] <= d && n[1] <= d && n[2] <= d && p.Fair() {
			return p, nil
		}
	}
	return FairSharePlan{}, ErrFairShareInfeasible
}

// projectScores returns exact numerators and a shared denominator. For
// checked campaigns each utility is at most 10*10000 and both numerator
// and denominator are at most (10*10000)^3. A zero denominator is invalid.
func (p FairSharePlan) projectScores() ([3]uint64, uint64) {
	u := p.utilityTotals()
	b := p.Contributions
	weights := [3]uint64{b[0] * u[1] * u[2], b[1] * u[0] * u[2], b[2] * u[0] * u[1]}
	var n [3]uint64
	for i, row := range p.Values {
		for j, v := range row {
			n[j] += weights[i] * v
		}
	}
	return n, u[0] * u[1] * u[2]
}
