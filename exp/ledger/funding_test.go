// Research microbenchmark. No transfers or persistent state.
package ledger

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/client/v2/common/models"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
)

// Generate fixed-size arithmetic so the benchmark includes the ABI, decoding,
// range checks and the entire comparison, without a loop or storage policy.
func fundingSource(n, m int, exact bool) string {
	var s strings.Builder
	line := func(f string, args ...any) { fmt.Fprintf(&s, f+"\n", args...) }
	line(`//tealgo:app
package funding
//tealgo:create
func Create() {}
//tealgo:method
func Pad() {}
//tealgo:readonly
func Check(data bytes) bool {`)
	line("Assert(Len(data) == %d, \"size\")", 8*(n+m+n*m))
	offset := 0
	read := func(name string, max int) {
		line("%s := ExtractUint64(data, %d)", name, offset)
		line("Assert(%s <= %d, \"range\")", name, max)
		offset += 8
	}
	var budgets, spending, utilities []string
	for i := range n {
		b := fmt.Sprint("b", i)
		read(b, 10000)
		line("Assert(%s > 0, \"empty\")", b)
		budgets = append(budgets, b)
	}
	for j := range m {
		x := fmt.Sprint("x", j)
		read(x, 10000)
		spending = append(spending, x)
	}
	line("total := %s", strings.Join(budgets, " + "))
	cap := 10000
	if exact && n == 4 {
		cap = 5000
	}
	line("Assert(total <= %d && total == %s, \"budget\")", cap, strings.Join(spending, " + "))
	for i := range n {
		var terms []string
		for j := range m {
			v := fmt.Sprintf("v%d%d", i, j)
			read(v, 10)
			terms = append(terms, v+" * "+spending[j])
		}
		u := fmt.Sprint("u", i)
		line("%s := %s", u, strings.Join(terms, " + "))
		line("Assert(%s > 0, \"utility\")", u)
		utilities = append(utilities, u)
	}
	if exact {
		if n > 4 {
			panic("denominator bound")
		}
		line("limit := %s", strings.Join(utilities, " * "))
	} else {
		line("limit := %d", 1000000+n-1)
	}
	for j := range m {
		var terms []string
		for i, u := range utilities {
			term := fmt.Sprintf("b%d * v%d%d", i, i, j)
			if exact {
				for k, other := range utilities {
					if i != k {
						term += " * " + other
					}
				}
			} else {
				term = fmt.Sprintf("(%s * 1000000 + %s - 1) / %s", term, u, u)
			}
			terms = append(terms, term)
		}
		line("if %s > limit { return false }", strings.Join(terms, " + "))
	}
	line(`return true
}
//tealgo:clear
func Clear() bool { return true }`)
	return s.String()
}

func fundingBytes(words []uint64) []byte {
	var data []byte
	for _, w := range words {
		data = binary.BigEndian.AppendUint64(data, w)
	}
	return data
}

func measureFunding(t *testing.T, a application, words []uint64, want bool) {
	t.Helper()
	for pads := 0; pads <= 1; pads++ {
		var g transaction.AtomicTransactionComposer
		add := func(p transaction.AddMethodCallParams) {
			if err := tealtest.Add(&g, p); err != nil {
				t.Fatal(err)
			}
		}
		for range pads {
			add(a.params(1000, "pad"))
		}
		add(a.params(1000, "check", fundingBytes(words)))
		r := must[transaction.SimulateResult](t)(g.Simulate(t.Context(), a.Node.Algod, models.SimulateRequest{})).SimulateResponse.TxnGroups[0]
		if r.FailureMessage != "" {
			if !strings.Contains(r.FailureMessage, "budget") {
				t.Fatal(r.FailureMessage)
			}
			continue
		}
		if r.AppBudgetAdded != uint64(700*(pads+1)) || r.AppBudgetConsumed == 0 || r.AppBudgetConsumed > r.AppBudgetAdded {
			t.Fatal("budget")
		}
		result := must[transaction.ExecuteResult](t)(g.Execute(a.Node.Algod, t.Context(), 4))
		if got := result.MethodResults[pads].ReturnValue; got != want {
			t.Fatalf("got %v want %v", got, want)
		}
		t.Logf("approval=%d accept=%t pads=%d units=%d/%d", len(a.Files["approval.bin"]), want, pads, r.AppBudgetConsumed, r.AppBudgetAdded)
		return
	}
	t.Fatal("no group fit")
}

func TestFundingCost(t *testing.T) {
	node := tealtest.StartAVM(t, 14)
	user := node.Account(t, 500_000_000)
	for _, shape := range [][2]int{{2, 2}, {2, 3}, {3, 3}, {3, 4}, {4, 4}, {4, 5}, {5, 5}, {6, 6}} {
		n, m := shape[0], shape[1]
		for _, exact := range []bool{true, false} {
			if exact && n > 4 {
				continue
			}
			t.Run(fmt.Sprintf("%dx%d/exact=%t", n, m, exact), func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "probe.go")
				if err := os.WriteFile(path, []byte(fundingSource(n, m, exact)), 0600); err != nil {
					t.Fatal(err)
				}
				c := tealtest.Build(t, path, nil)
				a := application{must[*tealtest.App](t)(node.Create(c, user, "create")), t, user, nil}
				words := make([]uint64, n+m+n*m)
				for i := range n {
					words[i] = 1
				}
				words[n] = uint64(n)
				for k := n + m; k < len(words); k++ {
					words[k] = 1
				}
				measureFunding(t, a, words, true)
				// The last project now improves one donor's utility at no cost to others.
				words[len(words)-1] = 2
				measureFunding(t, a, words, false)
				if n == 4 && m == 4 && exact {
					words[0], words[n] = 4997, 5000
					for i := range words[n+m:] {
						words[n+m+i] = 10
					}
					measureFunding(t, a, words, true)
					words[0], words[n] = 4998, 5001
					a.reject(1000, "check", fundingBytes(words))
				}
				if n == 3 && m == 3 {
					// A score of 1 + 1/900000 passes the relaxed threshold only.
					words = []uint64{1, 1, 9998, 10000, 0, 0, 9, 10, 9, 10, 9, 10, 1, 1, 1}
					measureFunding(t, a, words, !exact)
				}
				if n == 2 && m == 2 {
					words = []uint64{3, 1, 3, 1, 1, 0, 0, 1}
					measureFunding(t, a, words, true)
					words[2], words[3] = 2, 2
					measureFunding(t, a, words, false)
					for _, bad := range [][]uint64{
						words[:7],                        // short input
						{0, 1, 0, 1, 1, 1, 1, 1},         // empty contribution
						{1, 1, 1, 0, 1, 1, 1, 1},         // unspent funds
						{1, 1, 2, 0, 0, 1, 1, 0},         // zero utility
						{1, 1, 2, 0, 11, 1, 1, 0},        // excessive valuation
						{10000, 1, 10000, 1, 1, 1, 1, 1}, // excess budget
					} {
						a.reject(1000, "check", fundingBytes(bad))
					}
				}
			})
		}
	}
}
