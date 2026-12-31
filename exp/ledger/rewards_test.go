package ledger

import (
	"fmt"
	"math"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/types"
	"tealgo.dev/x/exp"
)

func TestRewards(t *testing.T) {
	n := tealtest.Start(t)
	sender := n.Account(t, 200_000_000)
	c := build(t, "rewards")
	a := newApplication(t, n, c, sender)
	check := func(method string, want uint64, valid bool, inputs ...any) {
		t.Helper()
		if !valid {
			t.Fatal(method, inputs)
		}
		a.want(want, 1000, method, inputs...)
	}
	const max = uint64(math.MaxUint64)
	for _, e := range []uint64{2, 4, 8, 16, 22, 32} {
		method := fmt.Sprintf("power%d", e)
		for _, row := range [][2]uint64{{0, 100}, {90, 100}, {max - 1, max}, {max, 1}} {
			want, ok := exp.RewardPower(row[0], row[1], e)
			check(method, want, ok, row[0], row[1])
		}
		a.reject(1000, method, 1, 0)
	}
	for _, w := range []uint64{0, 98_477_090, exp.RewardScale} {
		want, ok := exp.RewardBlend(max, w, 3, max-1, max)
		check("blend", want, ok, max, w, 3, max-1, max)
	}
	for _, row := range [][6]uint64{
		{90, 100, 1000, 3, 1, 10}, {90, 100, 1000, 3, 2, 10}, {90, 100, 1000, 3, 7, 10},
		{50, 100, 1000, 3, 0, 0}, {max - 1, max, max, 1, max, max},
	} {
		want, ok := exp.RewardShare(row[0], row[1], row[2], row[3], row[4], row[5])
		check("share", want, ok, row[0], row[1], row[2], row[3], row[4], row[5])
	}
	a.reject(1000, "blend", 100, exp.RewardScale+1, 1, 0, 0)
	a.reject(1000, "blend", 100, 0, 0, 0, 0)
	a.reject(1000, "blend", 100, 0, 3, 2, 1)
	a.reject(1000, "share", 90, 0, 1000, 3, 0, 0)
	a.reject(1000, "share", 90, 100, 1000, 3, 1, 0)

	members := []crypto.Account{sender, n.Account(t, 5_000_000), n.Account(t, 5_000_000)}
	who := [3]types.Address{members[0].Address, members[1].Address, members[2].Address}
	refuse := func(why string, who [3]types.Address, balance, target, budget, p, q, r uint64) {
		t.Helper()
		a.refuse(why, 1000, "snapshot", who[0], who[1], who[2], balance, target, budget, p, q, r)
	}
	for i := range who {
		bad := who
		bad[i] = types.Address{}
		refuse("invalid roster", bad, 97, 100, 4, 1, 1, 1)
		bad[i] = who[(i+1)%3]
		refuse("invalid roster", bad, 97, 100, 4, 1, 1, 1)
	}
	stranger := a
	stranger.sender = members[1]
	stranger.refuse("invalid budget", 1000, "snapshot", who[0], who[1], who[2], 97, 100, 4, 1, 1, 1)
	refuse("invalid budget", who, 97, 100, 0, 1, 1, 1)
	refuse("invalid budget", who, 97, 100, 98, 1, 1, 1)
	refuse("empty target", who, 97, 0, 4, 1, 1, 1)
	refuse("", who, 97, 100, 4, max, 1, 1)
	a.refuse("no snapshot", 1000, "collect", 0)
	// Each row is a round with its three payouts. They sum to the whole budget.
	for _, v := range []struct{ balance, target, budget, p, q, r, first, second, third uint64 }{
		{97, 100, 4, 1, 1, 1, 1, 2, 1},
		{9000, 10000, 1000, 1, 2, 7, 123, 213, 664},
		// With no contributions the budget is split alike, however low the treasury is.
		{1000, 1_000_000_000, 1000, 0, 0, 0, 334, 333, 333},
	} {
		round := newApplication(t, n, c, sender)
		round.call(1000, "snapshot", who[0], who[1], who[2], v.balance, v.target, v.budget, v.p, v.q, v.r)
		round.refuse("invalid budget", 1000, "snapshot", who[0], who[1], who[2], v.balance, v.target, v.budget, v.p, v.q, v.r)
		round.refuse("wrong sender", 1000, "collect", 1)
		round.refuse("wrong sender", 1000, "collect", 3)
		left := v.budget
		for _, slot := range []uint64{2, 0, 1} {
			member := round
			member.sender = members[slot]
			want := [3]uint64{v.first, v.second, v.third}[slot]
			member.want(want, 1000, "collect", slot)
			member.refuse("already paid", 1000, "collect", slot)
			left -= want
			round.has("collect", "remaining", left)
		}
		for slot, member := range members {
			again := round
			again.sender = member
			again.refuse("already paid", 1000, "collect", slot)
		}
		if left != 0 {
			t.Fatal("unallocated", left)
		}
	}
}
