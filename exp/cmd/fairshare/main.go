// Command fairshare checks a three-donor CL15 campaign offline.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"tealgo.dev/x/exp"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, diag io.Writer) int {
	var p exp.FairSharePlan
	if len(args) != len(p.Contributions) {
		fmt.Fprintln(diag, "usage: fairshare contribution,X,Y,Z contribution,X,Y,Z contribution,X,Y,Z")
		return 2
	}
	for i, arg := range args {
		row := strings.Split(arg, ",")
		if len(row) != 4 {
			fmt.Fprintf(diag, "donor %d: expected contribution,X,Y,Z\n", i+1)
			return 2
		}
		var values [4]uint64
		for j, s := range row {
			n, err := strconv.ParseUint(s, 10, 64)
			if err != nil {
				fmt.Fprintf(diag, "donor %d field %d: expected an unsigned decimal integer\n", i+1, j+1)
				return 2
			}
			values[j] = n
		}
		p.Contributions[i] = values[0]
		copy(p.Values[i][:], values[1:])
	}
	plan, err := p.Solve()
	if err != nil {
		fmt.Fprintln(diag, err)
		if errors.Is(err, exp.ErrFairShareInfeasible) {
			return 1
		}
		return 2
	}
	x := plan.Spending
	fmt.Fprintf(out, "Exact allocation in units: X=%d Y=%d Z=%d\n", x[0], x[1], x[2])
	return 0
}
