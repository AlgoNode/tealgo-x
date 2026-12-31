package exp

import (
	"math"
	"testing"
)

func TestQuotaDroop(t *testing.T) {
	for _, v := range []struct {
		yes, voters, seats, size uint64
		want                     bool
	}{
		{20, 100, 9, 2, false}, {21, 100, 9, 2, true},
		{100, 100, 9, 9, true}, {101, 100, 9, 2, false},
		{0, 0, 9, 2, false}, {1, 1, 1, 0, false}, {1, 1, 0, 1, false}, {1, 1, 2, 3, false},
		{1, 1, 65, 1, false}, {1, 1, math.MaxUint64, 1, false},
		{1<<63 - 1, math.MaxUint64, 1, 1, false}, {1 << 63, math.MaxUint64, 1, 1, true},
		{math.MaxUint64, math.MaxUint64, 64, 64, true},
	} {
		if got := QuotaDroop(v.yes, v.voters, v.seats, v.size); got != v.want {
			t.Errorf("%+v got %t", v, got)
		}
	}
	for voters := uint64(1); voters <= 100; voters++ {
		for seats := uint64(1); seats <= 64; seats++ {
			for size := uint64(1); size <= seats; size++ {
				floor := voters * size / (seats + 1)
				if QuotaDroop(floor, voters, seats, size) || !QuotaDroop(floor+1, voters, seats, size) {
					t.Fatal(voters, seats, size)
				}
			}
		}
	}
}

func TestQuotaMasks(t *testing.T) {
	const top = uint64(1) << 63
	const eligible = top | 15 // Five voters. With four winners, two supporters can fund one project.
	const winners = 15
	if QuotaSupports(top|1, winners, top) || !QuotaSupports(top, winners, top) {
		t.Fatal("strict preference")
	}
	seen, ok := QuotaAddSupport(0, eligible, 63, top, winners, top)
	if !ok || seen != top || QuotaBlocks(seen, eligible, winners, top) {
		t.Fatal("equality")
	}
	for _, bad := range []struct{ seen, voter, ballot uint64 }{
		{top, 63, top}, {top, 64, top}, {top, 12, top}, {16, 0, top}, {top, 1, top | 1}, {top, 1, 0},
	} {
		if got, ok := QuotaAddSupport(bad.seen, eligible, bad.voter, bad.ballot, winners, top); ok || got != bad.seen {
			t.Fatal(bad)
		}
	}
	seen, ok = QuotaAddSupport(seen, eligible, 1, top, winners, top)
	if !ok || seen != top|2 || !QuotaBlocks(seen, eligible, winners, top) {
		t.Fatal("strict quota")
	}
	if QuotaBlocks(seen|16, eligible, winners, top) || QuotaBlocks(seen, eligible, winners, 0) || QuotaBlocks(seen, eligible, winners, 31) {
		t.Fatal("invalid tally")
	}
}

func TestQuotaImpossible(t *testing.T) {
	for w := uint64(1); w < 256; w++ {
		for p := w; p != 0; p = (p - 1) & w {
			if QuotaBlocks(7, 7, w, p) {
				t.Fatal(w, p)
			}
		}
	}
}
