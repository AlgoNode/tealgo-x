package exp

import (
	"math"
	"testing"
)

func TestMatchingVectors(t *testing.T) {
	const top = math.MaxUint64
	for _, v := range [][4]uint64{
		{100, 100, 100, 75}, {25, 100, 100, 25},
		{1, 1, 1, 0}, {2, 2, 5, 0}, {2, 3, 5, 1}, {5, 5, 5, 3},
		{0, top, top, 0}, {top, top, top, 13835058055282163711},
		{top / 2, top / 2, top, 4611686018427387903},
	} {
		a, b, capacity, want := v[0], v[1], v[2], v[3]
		got, ok := MatchFractional(a, b, capacity)
		if !ok || got != want || MatchVerify(b, a, capacity, want) != (want > 0) ||
			MatchVerify(a, b, capacity, want+1) {
			t.Fatalf("fractional vector %v gave %d, %t", v, got, ok)
		}
	}
	for _, v := range [][3]uint64{{0, 0, 0}, {5, 4, 4}, {1, 2, 1}} {
		if _, ok := MatchFractional(v[0], v[1], v[2]); ok || MatchVerify(v[0], v[1], v[2], 0) {
			t.Fatalf("accepted invalid inputs %v", v)
		}
	}
	if _, _, ok := MatchResidual(5, 4, 5); ok {
		t.Fatal("accepted overfill")
	}
}

func TestMatchingSmallLots(t *testing.T) {
	for c := uint64(1); c <= 48; c++ {
		for a := uint64(0); a <= c; a++ {
			for b := uint64(0); b <= c; b++ {
				want := uint64(0)
				for want < min(a, b) && 4*(want+1)+c <= 2*(a+b) {
					want++
				}
				f, ok := MatchFractional(a, b, c)
				if !ok || f != want {
					t.Fatalf("fractional(%d, %d, %d) = %d, want %d", a, b, c, f, want)
				}
				x, y, ok := MatchResidual(a, b, f)
				if !ok || x+f != a || y+f != b {
					t.Fatalf("bad residuals %d, %d after %d of %d, %d", x, y, f, a, b)
				}
			}
		}
	}
}

// One trader with two orders gets all lots of the other side. See CL9.
func TestMatchingSplit(t *testing.T) {
	left := uint64(100)
	for _, want := range []uint64{75, 25} {
		fill, ok := MatchFractional(100, left, 100)
		if !ok || fill != want {
			t.Fatal(fill, ok)
		}
		left -= fill
	}
	if left != 0 {
		t.Fatal(left)
	}
}

func TestMatchingSequence(t *testing.T) {
	for _, greedy := range []bool{false, true} {
		left, right := [2]uint64{100, 100}, [2]uint64{100, 100}
		var sum uint64
		for _, pair := range [][2]int{{0, 0}, {0, 1}, {1, 0}} {
			i, j := pair[0], pair[1]
			fill, ok := MatchFractional(left[i], right[j], 100)
			if !ok {
				t.Fatal("invalid capacity")
			}
			if greedy {
				fill = MatchGreedy(left[i], right[j])
			}
			left[i], right[j], ok = MatchResidual(left[i], right[j], fill)
			if !ok {
				t.Fatal("overfill")
			}
			sum += fill
		}
		if greedy && sum != 100 || !greedy && sum != 125 {
			t.Fatalf("greedy=%t got %d lots", greedy, sum)
		}
	}
}
