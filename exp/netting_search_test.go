package exp

import (
	"bytes"
	"cmp"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// An outside audit found this pool. Ten participants with the lowest numbers owe
// each other one unit, and the start owes one of them. Taken in the order of
// their numbers, their 623,529 ways use up the budget before the large cycle.
func TestNettingDust(t *testing.T) {
	const large = 1_000_000_000
	edges := map[[2]byte]uint64{{10, 20}: large, {20, 30}: large, {30, 10}: large, {10, 0}: 1}
	for u := range byte(10) {
		for v := range byte(10) {
			if u != v {
				edges[[2]byte{u, v}] = 1
			}
		}
	}
	check := func(limit uint64) {
		t.Helper()
		parties, debts := NettingFind(edges, 10, limit)
		if !bytes.Equal(parties, []byte{10, 20, 30}) || !bytes.Equal(debts, nettingWords(large, large, large)) {
			t.Fatal(parties, debts)
		}
	}
	check(3)
	// Now the largest debt of the start leads to the small ones, and they lead
	// back. The first way of eight legs is as good as all others among them.
	delete(edges, [2]byte{10, 0})
	edges[[2]byte{10, 15}], edges[[2]byte{15, 0}] = large+1, 1
	for u := range byte(10) {
		edges[[2]byte{u, 10}] = 1
	}
	check(100)
}

// nettingAll looks at every cycle through start and leaves nothing out. It takes
// the edges in the same order, so it keeps the same one of equal cycles.
func nettingAll(edges map[[2]byte]uint64, start byte) (best []byte) {
	var next [256][]byte
	for from := range next {
		debt := func(to byte) uint64 { return edges[[2]byte{byte(from), to}] }
		for to := range 256 {
			if debt(byte(to)) > 0 {
				next[from] = append(next[from], byte(to))
			}
		}
		slices.SortStableFunc(next[from], func(a, b byte) int { return cmp.Compare(debt(b), debt(a)) })
	}
	var hi, lo uint64
	var walk func(path []byte, smallest uint64)
	walk = func(path []byte, smallest uint64) {
		from := path[len(path)-1]
		for _, to := range next[from] {
			offset := min(smallest, edges[[2]byte{from, to}])
			if to == start && nettingSize(len(path)) {
				if h, l := bits.Mul64(offset, uint64(len(path))); h > hi || h == hi && l > lo {
					hi, lo, best = h, l, bytes.Clone(path)
				}
			}
			if len(path) < 8 && !slices.Contains(path, to) {
				walk(append(bytes.Clone(path), to), offset)
			}
		}
	}
	walk([]byte{start}, ^uint64(0))
	return best
}

func TestNettingExhaustive(t *testing.T) {
	noise := rand.New(rand.NewPCG(10, 3))
	found := map[int]int{}
	for range 400 {
		n, edges := 3+noise.IntN(6), map[[2]byte]uint64{}
		// Few different amounts give many equal cycles, wide ones test the product.
		limit := []uint64{2, 5, 1000, ^uint64(0)}[noise.IntN(4)]
		share := 2 + noise.IntN(3)
		for u := range n {
			for v := range n {
				if u != v && noise.IntN(4) < share {
					edges[[2]byte{byte(u * 28), byte(v * 28)}] = noise.Uint64N(limit)
				}
			}
		}
		want := nettingAll(edges, 28)
		for range 2 { // the order of a map changes from run to run
			if got, _ := NettingFind(edges, 28, ^uint64(0)); !bytes.Equal(got, want) {
				t.Fatal(edges, got, want)
			}
		}
		found[len(want)]++
	}
	if found[0] == 0 || found[3] == 0 || found[4] == 0 || found[8] == 0 {
		t.Fatal(found)
	}
}
