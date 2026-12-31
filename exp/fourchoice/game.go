package main

import (
	"fmt"
	"math/big"
)

type solution struct {
	winner, rival []big.Rat
	loss          big.Rat
}

// solve specializes the packing simplex to the small, positive matrix game.
// Exact fractions let us certify both sides even at ties. For integer regret R
// and denominator d, maximize sum(z) with (R+d) z <= 1, z >= 0.
// The shift makes this bounded even when the loss is zero.
func (p *profile) solve() (*solution, error) {
	m := len(p.names)
	rhs := 2 * m
	t := make([][]big.Rat, m+1)
	basis := make([]int, m)
	for i := range t {
		t[i] = make([]big.Rat, rhs+1)
	}
	objective := t[m]
	for j := range m {
		for i := range m {
			t[j][i].SetInt64(p.regret[j][i] + p.scale)
		}
		basis[j] = m + j
		t[j][m+j].SetInt64(1)
		t[j][rhs].SetInt64(1)
		objective[j].SetInt64(-1)
	}
	for steps := 0; steps < 4096; steps++ {
		// Bland's rule uses the lowest eligible variable index on both ties.
		col := 0
		for col < rhs && objective[col].Sign() >= 0 {
			col++
		}
		if col == rhs {
			// The objective's slack coefficients give the dual solution.
			sum := &objective[rhs]
			if sum.Sign() <= 0 {
				return nil, fmt.Errorf("nonpositive game scale")
			}
			s := &solution{winner: make([]big.Rat, m), rival: make([]big.Rat, m)}
			for j, v := range basis {
				if v < m {
					s.winner[v].Quo(&t[j][rhs], sum)
				}
				s.rival[j].Quo(&objective[m+j], sum)
			}
			s.loss.Inv(sum)
			s.loss.Quo(&s.loss, big.NewRat(p.scale, 1))
			s.loss.Sub(&s.loss, big.NewRat(1, 1))
			if !p.certifies(s) {
				return nil, fmt.Errorf("failed optimality check")
			}
			return s, nil
		}
		row := -1
		var best, ratio big.Rat
		for j := range m {
			if t[j][col].Sign() <= 0 {
				continue
			}
			ratio.Quo(&t[j][rhs], &t[j][col])
			if cmp := ratio.Cmp(&best); row < 0 || cmp < 0 || cmp == 0 && basis[j] < basis[row] {
				row = j
				best.Set(&ratio)
			}
		}
		if row < 0 {
			return nil, fmt.Errorf("missing pivot")
		}
		pivot(t, row, col)
		basis[row] = col
	}
	return nil, fmt.Errorf("pivot limit reached")
}

func pivot(t [][]big.Rat, row, col int) {
	var factor, product big.Rat
	factor.Set(&t[row][col])
	for j := range t[row] {
		t[row][j].Quo(&t[row][j], &factor)
	}
	for i := range t {
		if i == row || t[i][col].Sign() == 0 {
			continue
		}
		factor.Set(&t[i][col])
		for j := range t[i] {
			product.Mul(&factor, &t[row][j])
			t[i][j].Sub(&t[i][j], &product)
		}
	}
}

// Check the original, unshifted game independently of the tableau. The
// upper and lower bounds meeting at the same loss prove optimality.
func (p *profile) certifies(s *solution) bool {
	for _, v := range [][]big.Rat{s.winner, s.rival} {
		var sum big.Rat
		for i := range v {
			if v[i].Sign() < 0 {
				return false
			}
			sum.Add(&sum, &v[i])
		}
		if sum.Cmp(big.NewRat(1, 1)) != 0 {
			return false
		}
	}
	for i := range p.names {
		var upper, lower, term big.Rat
		for j := range p.names {
			term.Mul(big.NewRat(p.regret[i][j], p.scale), &s.winner[j])
			upper.Add(&upper, &term)
			term.Mul(big.NewRat(p.regret[j][i], p.scale), &s.rival[j])
			lower.Add(&lower, &term)
		}
		if upper.Cmp(&s.loss) > 0 || lower.Cmp(&s.loss) < 0 {
			return false
		}
	}
	return true
}
