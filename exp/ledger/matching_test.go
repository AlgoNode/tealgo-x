package ledger

import (
	"math"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/types"
	"tealgo.dev/x/exp"
)

func TestMatching(t *testing.T) {
	n := tealtest.Start(t)
	sender := n.Account(t, 200_000_000)
	app := newApplication(t, n, build(t, "matching"), sender)
	const top = math.MaxUint64
	for _, v := range [][3]uint64{
		{100, 100, 100}, {25, 100, 100}, {100, 25, 100},
		{1, 1, 1}, {2, 2, 5}, {2, 3, 5}, {3, 2, 5}, {0, top, top},
		{top, top, top}, {top / 2, top / 2, top}, {top, 1, top},
	} {
		a, b, capacity := v[0], v[1], v[2]
		want, ok := exp.MatchFractional(a, b, capacity)
		if !ok {
			t.Fatal(v)
		}
		app.want(want, 1000, "fractional", a, b, capacity)
	}
	app.want(uint64(100), 1000, "greedy", 100, 100)
	app.want(uint64(2), 1000, "greedy", 2, 3)
	app.want([]any{uint64(25), uint64(25)}, 1000, "residual", 100, 100, 75)
	app.want([]any{uint64(7), uint64(5)}, 1000, "residual", 10, 8, 3)
	app.want(true, 1000, "verify", 100, 100, 100, 75)
	app.want(false, 1000, "verify", 100, 100, 100, 74)
	app.want(false, 1000, "verify", 1, 2, 1, 0)
	app.want(false, 1000, "verify", 0, 0, 0, 0)
	app.want(false, 1000, "verify", 1, 1, 1, 0)
	app.reject(1000, "fractional", 0, 0, 0)
	app.reject(1000, "fractional", 3, 2, 2)
	app.reject(1000, "fractional", 2, 3, 2)
	app.reject(1000, "residual", 3, 2, 3)

	owners := []crypto.Account{sender, n.Account(t, 5_000_000), n.Account(t, 5_000_000), n.Account(t, 5_000_000)}
	var who [4]types.Address
	for i := range who {
		who[i] = owners[i].Address
	}
	schedule := func(why string, who [4]types.Address, capacity uint64) {
		t.Helper()
		app.refuse(why, 1000, "schedule", who[0], who[1], who[2], who[3], capacity)
	}
	stranger := app
	stranger.sender = owners[1]
	stranger.refuse("invalid book", 1000, "schedule", who[0], who[1], who[2], who[3], 4)
	schedule("invalid book", who, 1)
	for i := range who {
		bad := who
		bad[i] = types.Address{}
		schedule("zero address", bad, 4)
		for j := range i {
			bad = who
			bad[i] = who[j]
			schedule("duplicate", bad, 4)
		}
	}
	app.refuse("no order", 1000, "authorize", 0)
	app.refuse("out of order", 1000, "execute", 0)
	app.call(1000, "schedule", who[0], who[1], who[2], who[3], 4)
	schedule("invalid book", who, 4)
	app.refuse("not owner", 1000, "authorize", 1)
	app.refuse("no order", 1000, "authorize", 4)
	for i := range owners {
		app.refuse("out of order", 1000, "execute", 0)
		owner := app
		owner.sender = owners[i]
		owner.want(uint64(1<<(i+1)-1), 1000, "authorize", uint64(i))
		owner.refuse("already authorized", 1000, "authorize", uint64(i))
	}
	app.refuse("out of order", 1000, "execute", 1)
	for i, want := range []uint64{3, 1, 1} {
		app.want(want, 1000, "execute", uint64(i))
		app.refuse("out of order", 1000, "execute", uint64(i))
	}
	app.refuse("out of order", 1000, "execute", 3)
	for k, v := range map[string]uint64{"a": 0, "x": 0, "b": 3, "y": 3} {
		app.has("execute", k, v)
	}
}
