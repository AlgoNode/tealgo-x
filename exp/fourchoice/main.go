// Command fourchoice computes a single-winner lottery from top-four ballots.
package main

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
)

const maxVoters = 1_000_000

var identifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// A row is a rival and a column a possible winner. Entries are in units
// of 1/scale, with scale = voter count times lcm(1,2,3,4,5).
type profile struct {
	names  []string
	regret [][]int64
	scale  int64
}

func readProfile(input io.Reader) (*profile, error) {
	limited := &io.LimitedReader{R: input, N: 1<<20 + 1}
	r := csv.NewReader(limited)
	r.FieldsPerRecord = -1
	names, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("candidate list: %w", err)
	}
	m := len(names)
	if m == 0 || m > 16 {
		return nil, fmt.Errorf("expected 1 to 16 candidates")
	}
	index := make(map[string]int, m)
	p := &profile{names: names, regret: make([][]int64, m)}
	for i, name := range names {
		if _, ok := index[name]; ok || !identifier.MatchString(name) {
			return nil, fmt.Errorf("invalid or duplicate candidate at position %d", i+1)
		}
		index[name] = i
		p.regret[i] = make([]int64, m)
	}
	r.FieldsPerRecord = 1 + min(4, m)
	for row := 2; ; row++ {
		ballot, err := r.Read()
		if limited.N == 0 {
			return nil, fmt.Errorf("input exceeds 1 MiB")
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ballot row %d: %w", row, err)
		}
		count, err := strconv.ParseInt(ballot[0], 10, 64)
		if err != nil || count <= 0 || count > maxVoters-p.scale/60 {
			return nil, fmt.Errorf("invalid count or too many voters on row %d", row)
		}
		rank := make([]int, m)
		for j, name := range ballot[1:] {
			i, ok := index[name]
			if !ok || rank[i] != 0 {
				return nil, fmt.Errorf("unknown or repeated candidate on row %d", row)
			}
			rank[i] = j + 1
		}
		p.add(rank, count)
	}
	if p.scale == 0 {
		return nil, fmt.Errorf("missing ballots")
	}
	return p, nil
}

func (p *profile) add(rank []int, count int64) {
	p.scale += 60 * count
	for a, r := range rank {
		for b, s := range rank {
			switch {
			case a == b:
				continue
			case r == 0 && s == 0:
				// This rival could be fifth, ahead of any other omitted winner.
				p.regret[a][b] += 12 * count
			case r != 0 && (s == 0 || s > r):
				p.regret[a][b] += 60 / int64(r) * count
			}
		}
	}
}

func run(input io.Reader, output io.Writer) error {
	p, err := readProfile(input)
	if err != nil {
		return err
	}
	result, err := p.solve()
	if err != nil {
		return err
	}
	out := bufio.NewWriter(output)
	fmt.Fprintln(out, "candidate\twinner\trival")
	for i, name := range p.names {
		fmt.Fprintf(out, "%s\t%s\t%s\n", name, result.winner[i].RatString(), result.rival[i].RatString())
	}
	fmt.Fprintln(out, "worst-case loss:", result.loss.RatString())
	return out.Flush()
}
func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
