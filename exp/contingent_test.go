package exp

import (
	"math"
	"testing"
)

func TestContingentReserve(t *testing.T) {
	const top = math.MaxUint64
	for _, v := range []struct{ k, price, bonus, failure, total uint64 }{
		{4, 700, 100, 300, 2800}, {4, 10, 100, 300, 300},
		{1, top, top, 0, top}, {2, top / 2, top, top, top}, {64, 0, 0, 0, 0},
	} {
		if got, ok := ContingentFailureReserve(v.k, v.bonus); !ok || got != v.failure {
			t.Fatal(v, got, ok)
		}
		if got, ok := ContingentReserve(v.k, v.price, v.bonus); !ok || got != v.total {
			t.Fatal(v, got, ok)
		}
	}
	for _, v := range [][3]uint64{{0, 1, 1}, {65, 1, 1}, {2, top/2 + 1, 0}, {3, 0, top/2 + 1}} {
		if _, ok := ContingentReserve(v[0], v[1], v[2]); ok {
			t.Fatal(v)
		}
	}
}

func TestContingentBooks(t *testing.T) {
	for owners := uint64(1); owners <= 64; owners++ {
		for k := uint64(1); k <= owners; k++ {
			limit, ok := ContingentReserve(k, 700, 100)
			if !ok {
				t.Fatal("valid terms")
			}
			var accepted uint64
			for i := uint64(0); i <= k; i++ {
				success, valid := ContingentSucceeded(accepted, owners, k)
				if !valid || success != (i == k) {
					t.Fatal(owners, k, i)
				}
				var claimed, sum uint64
				for j := uint64(0); j < i; j++ {
					index := owners - 1 - j
					next, payout, ok := ContingentClaim(true, accepted, claimed, owners, k, index, 700, 100)
					if !ok || (success && payout != 700) || (!success && payout != 100) {
						t.Fatal(owners, k, i, j)
					}
					claimed = next
					sum += payout
					if _, _, ok := ContingentClaim(true, accepted, claimed, owners, k, index, 700, 100); ok {
						t.Fatal("duplicate claim")
					}
				}
				if claimed != accepted || sum > limit {
					t.Fatal(accepted, claimed, sum, limit)
				}
				if i < k {
					next, ok := ContingentAccept(accepted, owners, k, owners-1-i)
					if !ok {
						t.Fatal(owners, k, i)
					}
					accepted = next
				}
			}
		}
	}
	for _, bad := range [][3]uint64{{0, 0, 0}, {0, 1, 2}, {0, 65, 1}, {8, 3, 1}, {7, 3, 2}} {
		if _, ok := ContingentSucceeded(bad[0], bad[1], bad[2]); ok {
			t.Fatal(bad)
		}
	}
	for _, owner := range []uint64{0, 6, 64, math.MaxUint64} {
		if _, ok := ContingentAccept(1, 6, 4, owner); ok {
			t.Fatal(owner)
		}
	}
	// Three owners take the bonus while the book is open, then a fourth accepts and
	// takes the price. That is more than the reserve, so no claim may come first.
	book := uint64(0b0111)
	reserve, _ := ContingentReserve(4, 10, 100)
	if full, _ := ContingentAccept(book, 6, 4, 3); full != 0b1111 || 3*100+10 <= reserve {
		t.Fatal(full, reserve)
	}
	if mask, amount, ok := ContingentClaim(false, book, 0, 6, 4, 0, 10, 100); ok || mask != 0 || amount != 0 {
		t.Fatal("claim on an open book", mask, amount)
	}
	if _, _, ok := ContingentClaim(true, 1, 2, 6, 4, 0, 1, 2); ok {
		t.Fatal("claim outside book")
	}
	if _, _, ok := ContingentClaim(true, 1, 0, 6, 4, 1, 1, 2); ok {
		t.Fatal("not accepted")
	}
	if _, ok := ContingentAccept(15, 6, 4, 4); ok {
		t.Fatal("book full")
	}
}

func TestContingentTerms(t *testing.T) {
	if !ContingentTerms(700, 100, 599) || ContingentTerms(700, 100, 600) ||
		ContingentTerms(700, 100, 650) || ContingentTerms(0, 0, 0) || ContingentTerms(math.MaxUint64, math.MaxUint64, 1) {
		t.Fatal("valuation margin")
	}
}
