package exp

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func nettingWords(values ...uint64) []byte {
	var out []byte
	for _, v := range values {
		out = binary.BigEndian.AppendUint64(out, v)
	}
	return out
}

func TestNettingSettle(t *testing.T) {
	const hi = math.MaxUint64
	for _, c := range []struct {
		who  []byte
		in   []byte
		want uint64
		out  []byte
	}{
		{[]byte{0, 7, 255}, nettingWords(90, 60, 80), 60, nettingWords(30, 0, 20)},
		{[]byte{1, 2, 3, 4}, nettingWords(hi, hi, hi, hi), hi, nettingWords(0, 0, 0, 0)},
		{[]byte{0, 1, 2, 3, 4, 5, 6, 7}, nettingWords(hi, 2, 3, 4, 5, 6, 7, 1), 1, nettingWords(hi-1, 1, 2, 3, 4, 5, 6, 0)},
	} {
		in := bytes.Clone(c.in)
		off, got, ok := NettingSettle(c.who, in)
		if !ok || off != c.want || !bytes.Equal(got, c.out) || !bytes.Equal(in, c.in) {
			t.Fatalf("participants %v got offset %d residuals %x ok %v", c.who, off, got, ok)
		}
	}
	for _, c := range []struct{ who, amounts []byte }{
		{nil, nil},
		{[]byte{1, 2}, nettingWords(1, 2)},
		{[]byte{1, 2, 3, 4, 5}, nettingWords(1, 2, 3, 4, 5)},
		{[]byte{0, 255, 0}, nettingWords(1, 2, 3)},
		{[]byte{0, 1, 2}, nettingWords(3, 0, 1)},
		{[]byte{0, 1, 2}, make([]byte, 23)},
		{[]byte{0, 1, 2}, make([]byte, 25)},
	} {
		if _, _, ok := NettingSettle(c.who, c.amounts); ok {
			t.Fatalf("accepted %v %x", c.who, c.amounts)
		}
	}
}

func TestNettingFind(t *testing.T) {
	for n := 1; n <= 9; n++ {
		edges := map[[2]byte]uint64{}
		for i := range n {
			edges[[2]byte{byte(i), byte((i + 1) % n)}] = uint64(i + 1)
		}
		parties, debts := NettingFind(edges, 0, uint64(n))
		if n != 3 && n != 4 && n != 8 {
			if parties != nil || debts != nil {
				t.Fatalf("accepted %d legs", n)
			}
			continue
		}
		if len(parties) != n || len(debts) != 8*n {
			t.Fatalf("missed %d legs", n)
		}
		for i := range n {
			if parties[i] != byte(i) || binary.BigEndian.Uint64(debts[8*i:]) != uint64(i+1) {
				t.Fatalf("bad edge %d", i)
			}
		}
		if p, _ := NettingFind(edges, 0, uint64(n-1)); p != nil {
			t.Fatal("exceeded work limit")
		}
		edges[[2]byte{byte(n - 1), 0}] = 0
		if p, _ := NettingFind(edges, 0, 100); p != nil {
			t.Fatal("followed zero debt")
		}
	}
	// A repeated interior vertex and a dead end precede two good cycles.
	edges := map[[2]byte]uint64{{0, 1}: 1, {1, 2}: 2, {2, 1}: 3, {0, 4}: 4, {4, 5}: 5, {5, 0}: 6, {0, 3}: 7, {3, 5}: 8}
	p, d := NettingFind(edges, 0, 100)
	if !bytes.Equal(p, []byte{0, 3, 5}) || !bytes.Equal(d, nettingWords(7, 8, 6)) {
		t.Fatalf("unexpected path %v %x", p, d)
	}
}

func TestNettingVolume(t *testing.T) {
	// Both cycles share the first edge. The longer cycle wins after ten probes.
	edges := map[[2]byte]uint64{{0, 1}: 1, {1, 2}: 1, {2, 0}: 1, {1, 3}: 1, {3, 4}: 1, {4, 5}: 1, {5, 6}: 1, {6, 7}: 1, {7, 8}: 1, {8, 0}: 1}
	for _, tc := range []struct {
		limit  uint64
		length int
	}{{2, 0}, {9, 3}, {10, 8}} {
		p, _ := NettingFind(edges, 0, tc.limit)
		if len(p) != tc.length {
			t.Fatal(tc, p)
		}
	}
	// A 3-leg cycle with full-width debts beats eight smaller legs.
	for edge := range edges {
		edges[edge] = ^uint64(0)
	}
	edges[[2]byte{1, 3}] = ^uint64(0) / 4
	p, _ := NettingFind(edges, 0, 10)
	if len(p) != 3 {
		t.Fatal(p)
	}
}
