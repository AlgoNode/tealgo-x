package exp

import (
	"math"
	"testing"
)

func TestReserves(t *testing.T) {
	const top = math.MaxUint64
	for _, v := range [][4]uint64{{0, 1, 1, 0}, {1, 1, 4, 0}, {1000, 1, 4, 250}, {top, top, top, top}, {top, top - 1, top, top - 1}} {
		if got, ok := ReserveActive(v[0], v[1], v[2]); !ok || got != v[3] {
			t.Fatal(v, got, ok)
		}
	}
	for _, v := range [][2]uint64{{0, 1}, {1, 0}, {3, 2}} {
		if _, ok := ReserveActive(10, v[0], v[1]); ok {
			t.Fatal(v)
		}
		if _, _, ok := ReserveOpen(5, 5, 1, 1, 1, 1, v[0], v[1]); ok {
			t.Fatal(v)
		}
	}
	a, b, ok := ReserveOpen(1000, 2000, 0, 0, 0, 123, 1, 4)
	if !ok || a != 250 || b != 500 {
		t.Fatal(a, b, ok)
	}
	if got, ok := ReserveQuote(a, b, 100); !ok || got != 142 {
		t.Fatal(got, ok)
	}
	x, y, a, b, out, ok := ReserveSwap(1000, 2000, a, b, 100, 142)
	if !ok || x != 1100 || y != 1858 || a != 350 || b != 358 || out != 142 {
		t.Fatal(x, y, a, b, out, ok)
	}
	if u, v, ok := ReserveOpen(x, y, a, b, 123, 123, 1, 4); !ok || u != a || v != b {
		t.Fatal(u, v, ok)
	}
	if u, v, ok := ReserveOpen(x, y, a, b, 123, 127, 1, 4); !ok || u != 275 || v != 464 {
		t.Fatal(u, v, ok)
	}
	if _, _, ok := ReserveOpen(x, y, a, b, 123, 122, 1, 4); ok {
		t.Fatal("round regression")
	}
	if _, _, ok := ReserveOpen(x, y, x+1, b, 123, 124, 1, 4); ok {
		t.Fatal("bad active amount")
	}
	for _, v := range [][6]uint64{{1, 1, 1, 1, 1, 0}, {1, 2, 1, 2, 1, 2}, {top, 100, 1, 10, 2, 0}, {top - 1, 100, top - 1, 100, 1, 0}, {10, 20, 11, 20, 1, 0}, {10, 20, 10, 21, 1, 0}, {10, 20, 0, 20, 1, 0}, {10, 20, 10, 0, 1, 0}, {10, 20, 10, 20, 0, 0}} {
		if _, _, _, _, _, ok := ReserveSwap(v[0], v[1], v[2], v[3], v[4], v[5]); ok {
			t.Fatal(v)
		}
	}
	if _, ok := ReserveQuote(top, top, 1); ok {
		t.Fatal("overflow")
	}
	if _, ok := ReserveQuote(top-1, top, 1); ok {
		t.Fatal("overflow of the unit above the balance")
	}
	if got, ok := ReserveQuote(top-2, top, 1); !ok || got != 1 {
		t.Fatal(got, ok)
	}
}

func TestReserveInvariant(t *testing.T) {
	for a := uint64(1); a <= 32; a++ {
		for b := uint64(1); b <= 32; b++ {
			for dx := uint64(1); dx <= 32; dx++ {
				x, y, u, v, out, ok := ReserveSwap(a+7, b+9, a, b, dx, 0)
				if ok != (b*dx >= a+1+dx) {
					t.Fatal(a, b, dx)
				}
				if ok && (x-u != 7 || y-v != 9 || (u+1)*v < (a+1)*b || (u+1)*(v-1) >= (a+1)*b || out != b-v) {
					t.Fatal("incorrect rounding or passive balance", a, b, dx)
				}
			}
		}
	}
}
