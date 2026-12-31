package exp

import (
	"math"
	"testing"
)

func TestRewardPower(t *testing.T) {
	const max = math.MaxUint64
	for _, tc := range []struct{ balance, target, exponent, weight uint64 }{
		{0, 100, 22, 0}, {50, 100, 22, 238}, {80, 100, 22, 7_378_697},
		{90, 100, 22, 98_477_090}, {95, 100, 22, 323_533_543},
		{99, 100, 22, 801_630_585}, {100, 100, 22, RewardScale},
		{max, 100, 22, RewardScale}, {max, max, 22, RewardScale},
		{90, 100, 2, 810_000_000}, {90, 100, 4, 656_100_000},
		{90, 100, 8, 430_467_210}, {90, 100, 16, 185_302_018},
		{90, 100, 32, 34_336_837}, {50, 100, 32, 0},
	} {
		if got, ok := RewardPower(tc.balance, tc.target, tc.exponent); !ok || got != tc.weight {
			t.Fatalf("%+v: got %d, %t", tc, got, ok)
		}
	}
	for _, e := range []uint64{0, 1, 3, 21, 33, max} {
		if _, ok := RewardPower(9, 10, e); ok {
			t.Fatalf("accepted exponent %d", e)
		}
	}
	for _, e := range []uint64{2, 4, 8, 16, 22, 32} {
		var last uint64
		for i := uint64(0); i <= 1001; i++ {
			w, ok := RewardPower(i, 1000, e)
			if !ok || w < last || w > RewardScale {
				t.Fatalf("balance %d exponent %d weight %d after %d", i, e, w, last)
			}
			last = w
		}
	}
}

func TestRewardShare(t *testing.T) {
	const max = math.MaxUint64
	for _, tc := range []struct{ balance, target, budget, members, contribution, total, want uint64 }{
		{90, 100, 1000, 3, 1, 10, 122}, {90, 100, 1000, 3, 2, 10, 212},
		{90, 100, 1000, 3, 7, 10, 663}, {0, 100, 1000, 3, 7, 10, 700},
		{0, 100, 1000, 3, 0, 0, 333}, {0, 100, 0, 3, 0, 0, 0},
		{max - 1, max, max, 1, max, max, max}, {max, max, max, max, 0, 1, 1},
	} {
		got, ok := RewardShare(tc.balance, tc.target, tc.budget, tc.members, tc.contribution, tc.total)
		if !ok || got != tc.want {
			t.Fatalf("%+v: got %d, %t", tc, got, ok)
		}
	}
	if _, ok := RewardShare(0, 0, 0, 1, 0, 0); ok {
		t.Fatal("accepted zero target")
	}
	for _, tc := range [][4]uint64{{RewardScale + 1, 1, 0, 0}, {0, 0, 0, 0}, {0, 2, 3, 2}, {0, 2, 1, 0}} {
		if _, ok := RewardBlend(100, tc[0], tc[1], tc[2], tc[3]); ok {
			t.Fatalf("accepted %v", tc)
		}
	}
}

// CL11 has these two cases.
func TestRewardMisuse(t *testing.T) {
	// A member with a second slot without points takes a second equal share.
	for slots, want := range map[uint64]uint64{3: 333, 4: 250} {
		if got, ok := RewardShare(100, 100, 1000, slots, 7, 10); !ok || got != want {
			t.Fatal(slots, got, ok)
		}
	}
	// Without contributions the whole budget is paid, even from an empty treasury.
	// One point of one member is enough for the other rule.
	for total, want := range map[uint64]uint64{0: 333, 1: 0} {
		if got, ok := RewardShare(0, 100, 1000, 3, 0, total); !ok || got != want {
			t.Fatal(total, got, ok)
		}
	}
}

func TestRewardBudget(t *testing.T) {
	for _, budget := range []uint64{0, 1, 2, 11, 1000, math.MaxUint64} {
		for _, weight := range []uint64{0, 1, 98_477_090, RewardScale - 1, RewardScale} {
			for a := uint64(0); a <= 7; a++ {
				for b := uint64(0); b <= 7; b++ {
					left := budget
					for _, contribution := range []uint64{a, b, 0} {
						amount, ok := RewardBlend(budget, weight, 3, contribution, a+b)
						if !ok || amount > left {
							t.Fatalf("budget %d, weight %d, points %d and %d", budget, weight, a, b)
						}
						left -= amount
					}
					// Each pot loses less than three units to flooring.
					if left > 4 {
						t.Fatalf("too much dust: %d", left)
					}
				}
			}
		}
	}
}

func TestRewardAllocation(t *testing.T) {
	for _, p := range [][3]uint64{{0, 0, 0}, {0, 1, 2}, {1, 1, 1}, {0, 0, math.MaxUint64}} {
		for _, w := range []uint64{0, 1, 500000000, RewardScale - 1, RewardScale} {
			for _, budget := range []uint64{0, 1, 2, 4, math.MaxUint64} {
				left := budget
				before := uint64(0)
				for i, points := range p {
					v, ok := RewardAllocation(budget, w, 3, uint64(i), before, points, p[0]+p[1]+p[2])
					if !ok || v > left {
						t.Fatal(p, w, budget, i, v)
					}
					left -= v
					before += points
				}
				if left != 0 {
					t.Fatal(p, w, budget, left)
				}
			}
		}
	}
	for _, p := range [][5]uint64{{0, 0, 0, 0, 0}, {1, 1, 0, 0, 1}, {1, 0, 1, 0, 0}, {2, 1, math.MaxUint64, 1, math.MaxUint64}} {
		if _, ok := RewardAllocation(1, 0, p[0], p[1], p[2], p[3], p[4]); ok {
			t.Fatal(p)
		}
	}
}
