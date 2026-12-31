package main

import (
	"bytes"
	"io"
	"math/big"
	"os"
	"strings"
	"testing"
)

func TestExamples(t *testing.T) {
	for _, tc := range []struct{ name, rows, loss string }{
		{"ten", "A\t8/23\t8/23\nB\t8/23\t8/23\nC\t7/23\t7/23\n", "32/115"},
		{"six", "A\t1/4\t1/4\nB\t1/4\t1/4\nC\t1/4\t1/4\nD\t1/4\t1/4\nE\t0\t0\nF\t0\t0\n", "11/40"},
		{"uneven", "A\t53/100\t1/4\nB\t19/50\t1/5\nC\t0\t0\nD\t9/100\t11/20\nE\t0\t0\nF\t0\t0\n", "47/200"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile("testdata/" + tc.name + ".csv")
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err := run(bytes.NewReader(data), &out); err != nil {
				t.Fatal(err)
			}
			if want := "candidate\twinner\trival\n" + tc.rows + "worst-case loss: " + tc.loss + "\n"; out.String() != want {
				t.Fatalf("got\n%s\nwant\n%s", out.String(), want)
			}
		})
	}
}

func TestOmissions(t *testing.T) {
	p, err := readProfile(strings.NewReader("A,B,C,D,E,F\n1,A,B,C,D\n"))
	if err != nil {
		t.Fatal(err)
	}
	expected := [6][6]int64{
		{0, 60, 60, 60, 60, 60},
		{0, 0, 30, 30, 30, 30},
		{0, 0, 0, 20, 20, 20},
		{0, 0, 0, 0, 15, 15},
		{0, 0, 0, 0, 0, 12},
		{0, 0, 0, 0, 12, 0},
	}
	for i, row := range expected {
		for j, v := range row {
			if p.scale != 60 || p.regret[i][j] != v {
				t.Fatalf("regret[%d][%d] = %d/%d", i, j, p.regret[i][j], p.scale)
			}
		}
	}
	s, err := p.solve()
	if err != nil {
		t.Fatal(err)
	}
	if s.loss.Sign() != 0 || s.winner[0].RatString() != "1" {
		t.Fatal("unanimous first choice")
	}
	s.loss.SetFrac64(1, 10)
	if p.certifies(s) {
		t.Fatal("accepted incorrect lower bound")
	}
}

func TestTiesAndCounts(t *testing.T) {
	for _, input := range []string{"A,B\n1,A,B\n1,B,A\n", "A,B\n3,B,A\n2,A,B\n1,A,B\n", "B,A\n500000,A,B\n500000,B,A\n"} {
		p, err := readProfile(strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		s, err := p.solve()
		if err != nil {
			t.Fatal(err)
		}
		if s.loss.RatString() != "1/4" || s.winner[0].RatString() != "1/2" {
			t.Fatal("expected even split")
		}
		s.winner[0].SetInt64(1)
		s.winner[1].SetInt64(0)
		if p.certifies(s) {
			t.Fatal("accepted nonoptimal lottery")
		}
	}
}

func TestSixteenCandidates(t *testing.T) {
	// Rotating the first four names through the whole roster makes each
	// position equally likely for every candidate. Symmetry gives the value.
	const names = "ABCDEFGHIJKLMNOP"
	var input strings.Builder
	input.WriteString(strings.Join(strings.Split(names, ""), ",") + "\n")
	for i := range len(names) {
		names4 := (names + names)[i : i+4]
		input.WriteString("1," + strings.Join(strings.Split(names4, ""), ",") + "\n")
	}
	p, err := readProfile(strings.NewReader(input.String()))
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.solve()
	if err != nil {
		t.Fatal(err)
	}
	// Uniformly average one ballot across all 16 x 16 rival-winner pairs.
	// Each omitted rival beats 11 other omitted names by 1/5.
	want := big.NewRat(15*60+14*30+13*20+12*15+12*11*12, 60*16*16)
	if s.loss.Cmp(want) != 0 {
		t.Fatalf("loss %v, want %v", &s.loss, want)
	}
}

func TestRejectMalformed(t *testing.T) {
	for _, input := range []string{"", "A,B\n", "A,A\n1,A,A", "A,B\n1,A,C", "A,B\n1,A,A", "A,B\n1,A", "A,B,C,D,E\n1,A,B,C,D,E", "A\n0,A", "A\n-1,A", "A\n1.5,A", "A\n1000000,A\n1,A", "A\n9223372036854775807,A", "A,\n1,A,", "A\n1,\"A", "A,B,C,D,E,F,G,H,I,J,K,L,M,N,O,P,Q\n1,A,B,C,D", "A\n1,A\n" + strings.Repeat("\n", 1<<20)} {
		if err := run(strings.NewReader(input), io.Discard); err == nil {
			t.Errorf("accepted %.50q", input)
		}
	}
}
