// Package ledger runs the programs of x/exp on a pinned private node.
package ledger

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/client/v2/common/models"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
	_ "tealgo.dev/x/internal/nofallback"
)

const programs = "../testdata/"

// contracts has the test of each example contract by the name of its package.
// mutants.sh breaks them too.
var contracts = map[string]func(*testing.T){
	"acquisition": TestContingent, "campaign": TestFairShare, "challenge": TestQuota, "clearing": TestNetting,
	"pool": TestReserves, "quotes": TestMatching, "treasury": TestRewards,
}

func must[T any](t *testing.T) func(T, error) T {
	t.Helper()
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// octets takes the bytes of an ABI value in either form of the SDK.
func octets(t *testing.T, v any) []byte {
	t.Helper()
	if b, ok := v.([]byte); ok {
		return b
	}
	var b []byte
	for _, x := range v.([]any) {
		b = append(b, x.(byte))
	}
	return b
}

type application struct {
	*tealtest.App
	t      *testing.T
	sender crypto.Account
	boxes  func(a application, method string, args []any) []types.AppBoxReference // or nil
}

// wrong ends the test with the names of the contract and of the method that did not
// do what it should. mutants.sh reads them.
func (a application) wrong(method, format string, args ...any) {
	a.t.Helper()
	var spec struct{ Name string }
	if err := json.Unmarshal(a.Files["contract.arc56.json"], &spec); err != nil {
		a.t.Fatal(err)
	}
	a.t.Fatalf("WRONG "+spec.Name+"."+strings.ToUpper(method[:1])+method[1:]+": "+format, args...)
}

// want makes a call and compares its result.
func (a application) want(want any, fee uint64, method string, args ...any) {
	a.t.Helper()
	if got := a.call(fee, method, args...); !reflect.DeepEqual(got, want) {
		a.wrong(method, "want %v of %v, got %v", want, args, got)
	}
}

// has compares a value in the global state after a call of the method.
func (a application) has(method, key string, want any) {
	a.t.Helper()
	if got := a.Global(a.t, key); !reflect.DeepEqual(got, want) {
		a.wrong(method, "want %s %v, got %v", key, want, got)
	}
}

func (a application) params(fee uint64, method string, args ...any) transaction.AddMethodCallParams {
	a.t.Helper()
	p := must[transaction.AddMethodCallParams](a.t)(a.Params(a.sender, method, args...))
	p.SuggestedParams.Fee = types.MicroAlgos(fee)
	p.SuggestedParams.LastRoundValid = p.SuggestedParams.FirstRoundValid + 100
	if a.boxes != nil {
		p.BoxReferences = a.boxes(a, method, args)
	}
	return p
}

func newApplication(t *testing.T, n *tealtest.Node, c *tealtest.Contract, sender crypto.Account, args ...any) application {
	t.Helper()
	a := application{&tealtest.App{Contract: c, Node: n}, t, sender, nil}
	a.log("approval=%d clear=%d", len(c.Files["approval.bin"]), len(c.Files["clear.bin"]))
	a.call(1000, "create", args...)
	return a
}

// call measures a signed call without simulation overrides, then submits it.
func (a application) call(fee uint64, method string, args ...any) any {
	a.t.Helper()
	return a.run(a.params(fee, method, args...))
}

func (a application) run(p transaction.AddMethodCallParams) any {
	a.t.Helper()
	fee, method := p.SuggestedParams.Fee, p.Method.Name
	var g transaction.AtomicTransactionComposer
	if err := tealtest.Add(&g, p); err != nil {
		a.t.Fatal(err)
	}
	r := must[transaction.SimulateResult](a.t)(g.Simulate(a.t.Context(), a.Node.Algod, models.SimulateRequest{})).SimulateResponse.TxnGroups[0]
	if r.FailureMessage != "" {
		a.wrong(method, "want an answer to %v, got refusal %.300v", p.MethodArgs, a.Node.Explain(errors.New(r.FailureMessage)))
	}
	if r.AppBudgetConsumed > r.AppBudgetAdded || r.AppBudgetConsumed == 0 || fee == 1000 && r.AppBudgetAdded != 700 {
		a.t.Fatalf("%s %d/%d %.300s", method, r.AppBudgetConsumed, r.AppBudgetAdded, r.FailureMessage)
	}
	a.log("%s %d/%d fee=%d", method, r.AppBudgetConsumed, r.AppBudgetAdded, fee)
	return must[transaction.ABIMethodResult](a.t)(a.Send(p)).ReturnValue
}

// log says what a call costs. mutants.sh reads only complaints.
func (a application) log(format string, args ...any) {
	a.t.Helper()
	if module == whole {
		a.t.Logf(format, args...)
	}
}

func (a application) reject(fee uint64, method string, args ...any) {
	a.t.Helper()
	a.refuse("", fee, method, args...)
}

// refuse wants a refusal with the text of a check, or with any for "".
func (a application) refuse(why string, fee uint64, method string, args ...any) {
	a.t.Helper()
	a.refused(why, a.params(fee, method, args...))
}

func (a application) refused(why string, p transaction.AddMethodCallParams) {
	a.t.Helper()
	_, err := a.Send(p)
	a.judge(why, p, err)
}

// judge compares the error of a group with the refusal that its call should get.
func (a application) judge(why string, p transaction.AddMethodCallParams, err error) {
	a.t.Helper()
	var f *tealtest.Failure
	if err == nil {
		a.wrong(p.Method.Name, "want refusal %q, got an answer to %v", why, p.MethodArgs)
	} else if !errors.As(a.Node.Explain(err), &f) {
		a.t.Fatalf("%s: %.300v", p.Method.Name, err)
	} else if why != "" && f.Message != why {
		a.wrong(p.Method.Name, "want refusal %q, got another one %.300v", why, f)
	}
}
