package exp

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
)

// FairSharePlan describes three contributions, three spends and a value
// per unit of spending for each donor (row) and project (column).
type FairSharePlan struct {
	Contributions [3]uint64
	Spending      [3]uint64
	Values        [3][3]uint64
}

// ErrFairShareInvalid indicates out-of-range contributions or valuations.
var ErrFairShareInvalid = errors.New("invalid CL15 campaign")

// ErrFairShareInfeasible means no whole-unit split satisfies Fair for these inputs.
var ErrFairShareInfeasible = errors.New("no exact integer CL15 allocation")

func (p FairSharePlan) budget() (uint64, error) {
	var total uint64
	for i, b := range p.Contributions {
		if b == 0 || b > 10000 {
			return 0, fmt.Errorf("%w: donor %d must contribute 1..10000 units", ErrFairShareInvalid, i+1)
		}
		total += b
		for j, v := range p.Values[i] {
			if v > 10 {
				return 0, fmt.Errorf("%w: donor %d value for %c exceeds 10", ErrFairShareInvalid, i+1, 'X'+j)
			}
		}
	}
	if total > 10000 {
		return 0, fmt.Errorf("%w: total contributions exceed 10000 units", ErrFairShareInvalid)
	}
	return total, nil
}

// utilityTotals assumes checked valuations and spending that sums to the budget.
func (p FairSharePlan) utilityTotals() [3]uint64 {
	var u [3]uint64
	for i, row := range p.Values {
		for j, v := range row {
			u[i] += v * p.Spending[j]
		}
	}
	return u
}

func (p FairSharePlan) utilities() ([3]uint64, bool) {
	budget, err := p.budget()
	var spent uint64
	for _, amount := range p.Spending {
		if amount > budget {
			return [3]uint64{}, false
		}
		spent += amount
	}
	if err != nil || spent != budget {
		return [3]uint64{}, false
	}
	u := p.utilityTotals()
	return u, u[0] != 0 && u[1] != 0 && u[2] != 0
}

// Encode returns the canonical 120-byte input for a well-formed proposal.
// Use Fair to test the scores before funding.
func (p FairSharePlan) Encode() ([]byte, bool) {
	if _, ok := p.utilities(); !ok {
		return nil, false
	}
	data := make([]byte, 0, 120)
	for _, row := range [5][3]uint64{p.Contributions, p.Spending, p.Values[0], p.Values[1], p.Values[2]} {
		for _, w := range row {
			data = binary.BigEndian.AppendUint64(data, w)
		}
	}
	return data, true
}

// Fair checks each project directly with rational arithmetic, independently
// of the common-denominator comparison in the on-chain package.
func (p FairSharePlan) Fair() bool {
	u, ok := p.utilities()
	if !ok {
		return false
	}
	for j := range p.Spending {
		var score big.Rat
		for i, b := range p.Contributions {
			score.Add(&score, big.NewRat(int64(b*p.Values[i][j]), int64(u[i])))
		}
		if score.Cmp(big.NewRat(1, 1)) > 0 {
			return false
		}
	}
	return true
}

// Snapshot reconstructs a donor's commitment from independently reviewed
// terms. Confirm the application address, code and live deadline separately.
func (p FairSharePlan) Snapshot(genesis [32]byte, appID, cutoff, deadline uint64, donors, projects [3][32]byte) ([32]byte, bool) {
	var zero [32]byte
	if appID == 0 || cutoff == 0 || deadline <= cutoff || deadline-cutoff < 10 || !p.Fair() {
		return zero, false
	}
	data := append([]byte("TealGo/CL15/windows"), genesis[:]...)
	data = binary.BigEndian.AppendUint64(data, appID)
	data = binary.BigEndian.AppendUint64(data, cutoff)
	data = binary.BigEndian.AppendUint64(data, deadline)
	seen := map[[32]byte]bool{zero: true}
	for _, list := range [2][3][32]byte{donors, projects} {
		for _, addr := range list {
			if seen[addr] {
				return zero, false
			}
			seen[addr] = true
			data = append(data, addr[:]...)
		}
	}
	plan, _ := p.Encode()
	return sha256.Sum256(append(data, plan...)), true
}
