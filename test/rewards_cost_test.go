package test

import (
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

// TestRewardsCost measures each action while a stream runs and keeps the table of
// the README true.
func TestRewardsCost(t *testing.T) {
	table := costs{}
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		add := func(name string, units uint64) { table.add(version, name, units) }
		a := create(t, n, version, "rewards/testdata/library.go", 10_000_000)
		who := accounts(2)
		add("Bytes of the test contract with all functions", uint64(len(a.Files["approval.bin"])))
		boxes := func(w types.Address) [][]byte { return names(1, w) }
		run := func(name string, w types.Address, method string, args ...any) {
			t.Helper()
			p := a.params(t, boxes(w), method, append([]any{1}, args...)...)
			if name != "" {
				add(name, a.units(t, p))
			}
			if _, text := a.call(t, boxes(w), method, append([]any{1}, args...)...); text != "" {
				t.Fatal(text)
			}
			n.Until(t, n.Now(t)+7)
		}
		run("`Start`", who[0], "start")
		run("", who[0], "add", who[0], 1_000_003)
		run("", who[0], "stream", 1_000_000_000, 100_000)
		run("`Add`, new member", who[1], "add", who[1], 777)
		run("`Add`", who[1], "add", who[1], 777)
		run("`Take`", who[1], "take", who[1])
		run("`Remove`", who[1], "remove", who[1], 777)
		run("`Share`", who[0], "share", 5_000)
		run("`Stream`", who[0], "stream", 1_000_000, 100_000)
		run("`Claimable`", who[0], "claimable", who[0])
		run("", who[1], "remove", who[1], 777)
		run("`Take`, last action of a member", who[1], "take", who[1])
		run("`Stop`", who[0], "stop")
		run("", who[0], "remove", who[0], 1_000_003)
		run("", who[0], "take", who[0])
		run("", who[0], "stop")
		run("`End`", who[0], "end")

		f := openField(t, n, version, false)
		u := n.Account(t, 10_000_000)
		f.fund(f.from, u, 1_000_000)
		add("Bytes of the example farm", uint64(len(f.Files["approval.bin"])))
		send := func(name string, p transaction.AddMethodCallParams) {
			t.Helper()
			add(name, f.units(t, p))
			for i, x := range p.MethodArgs {
				if tx, ok := x.(transaction.TransactionWithSigner); ok {
					tx.Txn.Group = types.Digest{} // the simulation has set it
					p.MethodArgs[i] = tx
				}
			}
			if _, err := f.Send(p); err != nil {
				t.Fatal(err)
			}
			n.Until(t, n.Now(t)+7)
		}
		send("Farm: `Fund`", f.request(f.from, "fund", n.Transfer(t, f.from, f.Address(), f.reward, 1_000_000), 1000))
		send("Farm: `Stake`, new member", f.stakeCall(u, memberBalance, 5000))
		send("Farm: `Stake`", f.stakeCall(u, 0, 5000))
		send("Farm: `Claim`", f.request(u, "claim"))
		send("Farm: `Unstake`", f.request(u, "unstake", 4000))
	})
	table.check(t, "rewards/README.md")
}
