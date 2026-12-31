package ledger

import (
	"math"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"tealgo.dev/x/exp"
)

func TestReserves(t *testing.T) {
	n := tealtest.Start(t)
	sender := n.Account(t, 200_000_000)
	app := newApplication(t, n, build(t, "reserves"), sender)
	const top = math.MaxUint64
	for _, v := range [][3]uint64{{1000, 1, 4}, {0, 1, 1}, {top, top - 1, top}, {1, 1, 4}} {
		want, ok := exp.ReserveActive(v[0], v[1], v[2])
		if !ok {
			t.Fatal(v)
		}
		app.want(want, 1000, "active", v[0], v[1], v[2])
	}
	for _, round := range []uint64{7, 9} {
		a, b, ok := exp.ReserveOpen(1100, 1858, 350, 358, 7, round, 1, 4)
		if !ok {
			t.Fatal(round)
		}
		app.want([]any{a, b}, 1000, "open", 1100, 1858, 350, 358, 7, round, 1, 4)
	}
	for _, v := range [][3]uint64{{250, 500, 100}, {1, 1, 1}, {top - 2, top, 1}, {top / 2, top, top / 2}} {
		want, ok := exp.ReserveQuote(v[0], v[1], v[2])
		if !ok {
			t.Fatal(v)
		}
		app.want(want, 1000, "quote", v[0], v[1], v[2])
	}
	x, y, a, b, out, ok := exp.ReserveSwap(1000, 2000, 250, 500, 100, 142)
	if !ok {
		t.Fatal("swap")
	}
	app.want([]any{x, y, a, b, out}, 1000, "swap", 1000, 2000, 250, 500, 100, 142)
	app.reject(1000, "active", 100, 1, 0)
	app.reject(1000, "active", 100, 0, 1)
	app.reject(1000, "active", 100, 3, 2)
	app.reject(1000, "open", 10, 10, 5, 5, 7, 6, 1, 2)
	app.reject(1000, "open", 10, 10, 5, 5, 0, 0, 1, 2)
	app.reject(1000, "open", 10, 10, 5, 5, 7, 7, 0, 2)
	app.reject(1000, "open", 10, 10, 11, 5, 7, 7, 1, 2)
	app.reject(1000, "quote", 0, 10, 1)
	app.reject(1000, "quote", 1, 0, 1)
	app.reject(1000, "quote", 1, 10, 0)
	app.reject(1000, "quote", uint64(top), 10, 1)
	app.reject(1000, "swap", uint64(top), 10, 1, 10, 1, 0)
	app.reject(1000, "swap", 10, 10, 5, 11, 1, 0)
	app.reject(1000, "swap", 10, 10, 1, 1, 1, 0)
	// Nine tenths of (2, 100) are (1, 90), rounded.
	app.reject(1000, "swap", 2, 100, 1, 90, 1, 31)
	app.want([]any{uint64(3), uint64(70), uint64(2), uint64(60), uint64(30)}, 1000, "swap", 2, 100, 1, 90, 1, 30)

	other := app
	other.sender = n.Account(t, 10_000_000)
	for _, method := range []string{"trade", "tradeBack"} {
		other.refuse("invalid trade", 1000, method, 100, 1)
		app.refuse("invalid trade", 1000, method, 100, 0)
		app.refuse("slippage", 1000, method, 100, 143)
	}
	other.refuse("cannot retire", 1000, "retire")
	// Trades of one group are in one round.
	type trade struct {
		method      string
		amount, out uint64
	}
	trades := func(a application, x, y uint64, rows ...trade) {
		t.Helper()
		var group transaction.AtomicTransactionComposer
		for _, r := range rows {
			if err := tealtest.Add(&group, a.params(1000, r.method, r.amount, 1)); err != nil {
				t.Fatal(err)
			}
		}
		result, err := group.Execute(n.Algod, t.Context(), 4)
		if err != nil {
			a.wrong(rows[0].method, "refused %v: %v", rows, n.Explain(err))
		}
		for i, r := range rows {
			if got := result.MethodResults[i].ReturnValue; got != r.out {
				a.wrong(r.method, "want %d of %d, got %v", r.out, r.amount, got)
			}
		}
		last := rows[len(rows)-1].method
		a.has(last, "x", x)
		a.has(last, "y", y)
	}
	// CL14 has these trades. A new quarter for the second would pay 71.
	trades(app, 1150, 1814, trade{"trade", 100, 142}, trade{"trade", 50, 44})
	app.want(uint64(116), 1000, "trade", 100, 116)
	app.refuse("invalid trade", 1000, "trade", 100, 0)
	app.want([]any{uint64(1250), uint64(1698)}, 1000, "retire")
	app.refuse("cannot retire", 1000, "retire")
	app.refuse("invalid trade", 1000, "trade", 100, 1)
	app.refuse("invalid trade", 1000, "tradeBack", 100, 1)
	// The way back in the same round pays 99 of the 100. The price of the whole
	// pool would pay 78.
	back := newApplication(t, n, app.Contract, sender)
	trades(back, 1001, 2000, trade{"trade", 100, 142}, trade{"tradeBack", 142, 99})
	back.has("tradeBack", "a", uint64(251))
	back.has("tradeBack", "b", uint64(500))
	// In a later round the pool sells a quarter of what it has, in either direction.
	_, _, _, _, out, _ = exp.ReserveSwap(2000, 1001, 500, 250, 90, 1)
	back.want(out, 1000, "tradeBack", 90, out)
	back.has("tradeBack", "x", 1001-out)
	back.has("tradeBack", "y", uint64(2090))
	back.has("tradeBack", "a", 250-out)
	back.has("tradeBack", "b", uint64(590))
}
