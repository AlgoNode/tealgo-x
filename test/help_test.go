package test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/AlgoNode/tealgo/compiler"
	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/client/v2/common/models"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
	_ "tealgo.dev/x/internal/nofallback"
)

// module is the repository, or a broken copy of it for mutants.sh.
func module() string { return cmp.Or(os.Getenv("X_BROKEN"), "..") }

// both runs a test on nodes with the rules for AVM 13 and 14, a broken copy only
// with the latter. The clock stands still from the beginning, and only Until moves
// it. Otherwise each block has the time of day, a call reads that of the block
// before, and a second between them depends on how busy the machine is.
func both(t *testing.T, test func(t *testing.T, n *tealtest.Node, version int)) {
	for _, version := range []int{13, 14} {
		if version == 13 && os.Getenv("X_BROKEN") != "" {
			continue
		}
		t.Run([]string{"avm13", "avm14"}[version-13], func(t *testing.T) {
			n := tealtest.StartAVM(t, version)
			n.Pay(t, n.Faucet.Address, 0) // the first block sets the time
			n.Until(t, n.Now(t))
			test(t, n, version)
		})
	}
}

func must[T any](t testing.TB) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// boxed is an application whose calls name their boxes. Nothing is simulated.
type boxed struct {
	*tealtest.App
	from crypto.Account
}

func create(t *testing.T, n *tealtest.Node, version int, path string, funds uint64, args ...any) boxed {
	t.Helper()
	from := n.Account(t, 1_000_000_000)
	c := tealtest.BuildWith(t, module()+"/"+path, compiler.Options{AVM: version})
	a := must[*tealtest.App](t)(n.Create(c, from, "create", args...))
	n.Pay(t, a.Address(), funds)
	return boxed{a, from}
}

func (a boxed) params(t testing.TB, boxes [][]byte, method string, args ...any) transaction.AddMethodCallParams {
	t.Helper()
	p := must[transaction.AddMethodCallParams](t)(a.Params(a.from, method, args...))
	for _, name := range boxes {
		p.BoxReferences = append(p.BoxReferences, types.AppBoxReference{AppID: a.ID, Name: name})
	}
	return p
}

// call returns the result, or the text of the check that refused the call. Every
// other failure ends the test.
func (a boxed) call(t testing.TB, boxes [][]byte, method string, args ...any) (any, string) {
	t.Helper()
	r, err := a.Send(a.params(t, boxes, method, args...))
	return r.ReturnValue, refusal(t, err)
}

func refusal(t testing.TB, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var f *tealtest.Failure
	if !errors.As(err, &f) {
		// The programs approve, but an account cannot pay or an asset is missing.
		if strings.Contains(err.Error(), "TransactionPool.Remember") {
			return "refused by the ledger"
		}
		t.Fatal(err)
	}
	if f.Message == "" {
		return "trap at " + f.Source
	}
	return f.Message
}

// together sends calls as one group and returns their results.
func (a boxed) together(t testing.TB, calls ...transaction.AddMethodCallParams) []any {
	t.Helper()
	var g transaction.AtomicTransactionComposer
	for _, p := range calls {
		if err := tealtest.Add(&g, p); err != nil {
			t.Fatal(err)
		}
	}
	done, err := g.Execute(a.Node.Algod, context.Background(), 4)
	if err != nil {
		t.Fatal("WRONG a group is refused: ", refusal(t, a.Node.Explain(err)))
	}
	var out []any
	for _, r := range done.MethodResults {
		out = append(out, r.ReturnValue)
	}
	return out
}

// box is the contents of a box, or nil without one.
func (a boxed) box(t testing.TB, name []byte) []byte {
	t.Helper()
	all := must[[][]byte](t)(a.boxes())
	if !slices.ContainsFunc(all, func(b []byte) bool { return string(b) == string(name) }) {
		return nil
	}
	b, err := a.Node.Algod.GetApplicationBoxByName(a.ID, name).Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return b.Value
}

func (a boxed) boxes() (names [][]byte, err error) {
	r, err := a.Node.Algod.GetApplicationBoxes(a.ID).Do(context.Background())
	for _, b := range r.Boxes {
		names = append(names, b.Name)
	}
	return names, err
}

// units is what a call would cost, without sending it.
func (a boxed) units(t testing.TB, p transaction.AddMethodCallParams) uint64 {
	t.Helper()
	var g transaction.AtomicTransactionComposer
	if err := tealtest.Add(&g, p); err != nil {
		t.Fatal(err)
	}
	r, err := g.Simulate(context.Background(), a.Node.Algod, models.SimulateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	row := r.SimulateResponse.TxnGroups[0]
	if row.FailureMessage != "" {
		t.Fatal(row.FailureMessage)
	}
	return row.AppBudgetConsumed
}

// costs has the rows of a table for each version of the AVM.
type costs map[int][]cost

type cost struct {
	name  string
	units uint64
}

func (c costs) add(version int, name string, units uint64) {
	c[version] = append(c[version], cost{name, units})
}

// check needs each row in a README, so that its numbers stay true.
func (c costs) check(t *testing.T, readme string) {
	t.Helper()
	if len(c[13]) == 0 || len(c[13]) != len(c[14]) {
		t.Fatal("no numbers")
	}
	text := must[[]byte](t)(os.ReadFile("../" + readme))
	for i, v14 := range c[14] {
		row := fmt.Sprintf("| %s | %d | %d |", v14.name, c[13][i].units, v14.units)
		if t.Log(row); !bytes.Contains(text, []byte(row+"\n")) {
			t.Errorf("%s does not have this row: %s", readme, row)
		}
	}
}
