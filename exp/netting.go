package exp

import (
	"cmp"
	"encoding/binary"
	"math/bits"
	"slices"
)

func nettingSize(n int) bool { return n == 3 || n == 4 || n == 8 }

// NettingSettle computes the maximum common offset and the residuals, or
// reports an invalid cycle. Debts are big-endian uint64 amounts in the
// order of the one-byte participants. The last owes the first.
func NettingSettle(parties, debts []byte) (offset uint64, residuals []byte, ok bool) {
	n := len(parties)
	if !nettingSize(n) || len(debts) != 8*n {
		return 0, nil, false
	}
	var seen [256]bool
	values := make([]uint64, n)
	for i, who := range parties {
		values[i] = binary.BigEndian.Uint64(debts[i*8:])
		if seen[who] || values[i] == 0 {
			return 0, nil, false
		}
		seen[who] = true
	}
	offset = slices.Min(values)
	for _, amount := range values {
		residuals = binary.BigEndian.AppendUint64(residuals, amount-offset)
	}
	return offset, residuals, true
}

// NettingFind searches for a simple directed cycle through start. The
// caller supplies one balance per ordered pair of participants for a single
// clearing pool. Probe up to limit positive edges in depth-first order,
// maximizing total debt cleared among completed cycles. From each participant the
// largest debt comes first, and of equal ones that to the lowest number. An edge
// that eight legs would not make better than the best cycle so far ends its list.
// With enough probes the result is the best cycle there is. Keep the first tie.
// A nil result means no cycle was found within the probe budget.
func NettingFind(edges map[[2]byte]uint64, start byte, limit uint64) (parties, debts []byte) {
	var next [256][]byte
	for edge, amount := range edges {
		if amount > 0 {
			next[edge[0]] = append(next[edge[0]], edge[1])
		}
	}
	for i := range next {
		slices.SortFunc(next[i], func(a, b byte) int {
			from := byte(i)
			return cmp.Or(cmp.Compare(edges[[2]byte{from, b}], edges[[2]byte{from, a}]), cmp.Compare(a, b))
		})
	}
	path := []byte{start}
	var hi, lo uint64
	var search func(byte, uint64)
	search = func(from byte, smallest uint64) {
		for _, to := range next[from] {
			if limit == 0 {
				return
			}
			limit--
			offset := min(smallest, edges[[2]byte{from, to}])
			if h, l := bits.Mul64(offset, 8); h < hi || h == hi && l <= lo {
				return // the next debts are not larger
			}
			if to == start && nettingSize(len(path)) {
				h, l := bits.Mul64(offset, uint64(len(path)))
				if h > hi || h == hi && l > lo {
					hi, lo = h, l
					parties = append(parties[:0], path...)
				}
				continue
			}
			if len(path) == 8 || slices.Contains(path, to) {
				continue
			}
			path = append(path, to)
			search(to, offset)
			path = path[:len(path)-1]
		}
	}
	search(start, ^uint64(0))
	for i, from := range parties {
		to := parties[(i+1)%len(parties)]
		debts = binary.BigEndian.AppendUint64(debts, edges[[2]byte{from, to}])
	}
	return parties, debts
}
