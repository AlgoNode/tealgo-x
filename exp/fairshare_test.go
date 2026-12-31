package exp

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func ExampleFairSharePlan() {
	p := FairSharePlan{
		Contributions: [3]uint64{3, 2, 1},
		Spending:      [3]uint64{2, 1, 3},
		Values:        [3][3]uint64{{0, 0, 10}, {2, 0, 0}, {0, 1, 0}},
	}
	plan, valid := p.Encode()
	fmt.Println(len(plan), valid, p.Fair())
	p.Spending = [3]uint64{1, 2, 3}
	fmt.Println(p.Fair())
	// Output:
	// 120 true true
	// false
}

func TestFairShareExact(t *testing.T) {
	// Disjoint preferences require every project to receive its donor's
	// contribution. A single unit shifted from one project always fails.
	for a := uint64(1); a <= 8; a++ {
		for b := uint64(1); b <= 8; b++ {
			for c := uint64(1); c <= 8; c++ {
				p := FairSharePlan{[3]uint64{a, b, c}, [3]uint64{b, c, a}, [3][3]uint64{{0, 0, 10}, {1, 0, 0}, {0, 3, 0}}}
				if !p.Fair() {
					t.Fatal(p)
				}
				p.Spending[0]--
				p.Spending[1]++
				if p.Fair() {
					t.Fatal(p)
				}
			}
		}
	}
	p := FairSharePlan{[3]uint64{1, 1, 9998}, [3]uint64{10000, 0, 0}, [3][3]uint64{{9, 10, 9}, {10, 9, 10}, {1, 1, 1}}}
	if _, ok := p.Encode(); !ok || p.Fair() {
		t.Fatal("score exceeds one by 1/900000")
	}
	p.Values[0][1] = 9
	if !p.Fair() {
		t.Fatal("dominated projects")
	}
	for i := range 5 {
		bad := p
		switch i {
		case 0:
			bad.Contributions[2]++
		case 1:
			bad.Spending[0]--
		case 2:
			bad.Values[1][0] = 11
		case 3:
			bad.Values[2][0] = 0
		case 4:
			bad.Spending[2] = ^uint64(0)
		}
		if _, ok := bad.Encode(); ok || bad.Fair() {
			t.Fatal(bad)
		}
	}
}

func TestFairShareSnapshot(t *testing.T) {
	genesis := [32]byte{7}
	d := [3][32]byte{{1}, {2}, {3}}
	r := [3][32]byte{{4}, {5}, {6}}
	p := FairSharePlan{[3]uint64{3, 2, 1}, [3]uint64{2, 1, 3}, [3][3]uint64{{1, 1, 1}, {2, 2, 2}, {3, 3, 3}}}
	data, valid := p.Encode()
	if !valid || len(data) != 120 {
		t.Fatal("encoding")
	}
	for i, v := range []uint64{3, 2, 1, 2, 1, 3, 1, 1, 1, 2, 2, 2, 3, 3, 3} {
		if binary.BigEndian.Uint64(data[i*8:]) != v {
			t.Fatal(i)
		}
	}
	want, ok := p.Snapshot(genesis, 42, 89, 99, d, r)
	if !ok {
		t.Fatal("fixture")
	}
	for _, window := range [][2]uint64{{0, 10}, {10, 10}, {10, 19}, {20, 1}, {^uint64(0), 0}} {
		if _, ok := p.Snapshot(genesis, 42, window[0], window[1], d, r); ok {
			t.Fatal("bad window", window)
		}
	}
	for i := range 9 {
		net, donors, projects, q := genesis, d, r, p
		id, cutoff, end := uint64(42), uint64(89), uint64(99)
		switch i {
		case 0:
			net[1]++
		case 1:
			id++
		case 2:
			end++
		case 3:
			donors[0], donors[1] = donors[1], donors[0]
		case 4:
			projects[0], projects[1] = projects[1], projects[0]
		case 5:
			q.Contributions = [3]uint64{2, 3, 1}
		case 6:
			q.Spending = [3]uint64{1, 2, 3}
		case 8:
			cutoff--
		case 7:
			q.Values[2] = [3]uint64{4, 4, 4}
		}
		if got, ok := q.Snapshot(net, id, cutoff, end, donors, projects); !ok || got == want {
			t.Fatal("unbound field", i)
		}
	}
	for _, bad := range [][32]byte{{}, d[0], r[2]} {
		r[0] = bad
		if _, ok := p.Snapshot(genesis, 42, 89, 99, d, r); ok {
			t.Fatal("bad roster")
		}
	}
}
