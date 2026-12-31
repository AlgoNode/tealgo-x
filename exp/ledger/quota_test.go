package ledger

import (
	"math"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/types"
	"tealgo.dev/x/exp"
)

func TestQuota(t *testing.T) {
	n := tealtest.Start(t)
	sender := n.Account(t, 200_000_000)
	c := build(t, "quota")
	app := newApplication(t, n, c, sender)
	const high = uint64(1) << 63
	const all = uint64(math.MaxUint64)
	for _, v := range [][4]uint64{
		{20, 100, 9, 2}, {21, 100, 9, 2}, {0, 0, 9, 2}, {1, 1, 1, 0}, {1, 1, 2, 3}, {101, 100, 9, 2},
		{high - 1, all, 1, 1}, {high, all, 1, 1}, {all, all, 64, 64}, {all, all, all, 1},
	} {
		a, b, c, d := v[0], v[1], v[2], v[3]
		app.want(exp.QuotaDroop(a, b, c, d), 1000, "droop", a, b, c, d)
	}
	for _, v := range [][3]uint64{
		{0, 1, 2}, {all, all, all}, {all, all >> 1, all}, {high | 1, 1, high}, {high | 3, 1, high | 1}, {all, 0x5555555555555555, 0xaaaaaaaaaaaaaaab},
	} {
		a, b, c := v[0], v[1], v[2]
		app.want(exp.QuotaSupports(a, b, c), 1000, "supports", a, b, c)
	}
	const eligible = high | 15
	const winners = uint64(15)
	seen := uint64(0)
	for _, index := range []uint64{63, 1} {
		want, ok := exp.QuotaAddSupport(seen, eligible, index, high, winners, high)
		if !ok {
			t.Fatal(index)
		}
		app.want(want, 1000, "addSupport", seen, eligible, index, high, winners, high)
		seen = want
		app.want(exp.QuotaBlocks(seen, eligible, winners, high), 1000, "blocks", seen, eligible, winners, high)
	}
	app.want(false, 1000, "blocks", seen|16, eligible, winners, high)
	app.want(false, 1000, "blocks", seen, eligible, winners, 31)
	for _, bad := range [][3]uint64{{seen, 63, high}, {seen, 64, high}, {seen, 4, high}, {16, 0, high}, {seen, 2, high | 1}, {seen, 2, 0}} {
		app.reject(1000, "addSupport", bad[0], eligible, bad[1], bad[2], winners, high)
	}

	app.want(false, 1000, "blocks", 7, 7, 1, 1) // nothing better than the winners
	app.want(false, 1000, "blocks", 7, 7, 3, 1)

	voters := []crypto.Account{sender, n.Account(t, 5_000_000), n.Account(t, 5_000_000)}
	a, b, d := voters[0].Address, voters[1].Address, voters[2].Address
	stranger := app
	stranger.sender = voters[1]
	app.refuse("invalid election", 1000, "election", a, b, d, 15, 0)
	stranger.refuse("invalid election", 1000, "election", a, b, d, 15, 10)
	for _, bad := range [][3]types.Address{{{}, b, d}, {a, {}, d}, {a, b, {}}, {a, a, d}, {a, b, a}, {a, b, b}} {
		app.refuse("invalid roster", 1000, "election", bad[0], bad[1], bad[2], 15, 10)
	}
	app.refuse("invalid ballot", 1000, "vote", 0, 4)
	app.refuse("invalid selection", 1000, "select", 0, 1)
	app.refuse("invalid challenge", 1000, "challenge", 4)

	// election collects the ballots of the three and gives the app in the round
	// after them. A voter with the ballot none stays away.
	const none = all
	election := func(ballots ...uint64) application {
		t.Helper()
		e := newApplication(t, n, c, sender)
		e.call(1000, "election", a, b, d, 15, 12)
		end := n.Round(t) + 13
		e.has("election", "end", end)
		e.refuse("invalid election", 1000, "election", a, b, d, 15, 10)
		for i, ballot := range ballots {
			voter := e
			voter.sender = voters[i]
			voter.refuse("wrong sender", 1000, "vote", (i+1)%3, 4)
			voter.refuse("wrong sender", 1000, "vote", 3, 4)
			voter.refuse("invalid ballot", 1000, "vote", i, 16)
			if ballot != none {
				voter.call(1000, "vote", i, ballot)
				voter.refuse("already voted", 1000, "vote", i, 8)
			}
		}
		// The winners have no name before the last ballot, so no ballot can answer them.
		n.UntilRound(t, end-1)
		e.refuse("invalid selection", 1000, "select", 0, 1)
		e.has("select", "selected", uint64(0))
		n.UntilRound(t, end)
		late := e
		late.sender = voters[2]
		late.refuse("invalid ballot", 1000, "vote", 2, 4)
		e.refuse("invalid challenge", 1000, "challenge", 4)
		late.refuse("invalid selection", 1000, "select", 0, 1)
		e.refuse("invalid seats", 1000, "select", 1, 1)
		e.refuse("invalid seats", 1000, "select", 0, 64)
		e.refuse("invalid seats", 1000, "select", 64, 0)
		e.refuse("outside election", 1000, "select", 0, 4)
		e.call(1000, "select", 0, 1)
		e.has("select", "selected", uint64(3))
		e.refuse("invalid selection", 1000, "select", 0, 2)
		e.refuse("invalid challenge", 1000, "challenge", 16)
		return e
	}
	e := election(4, 4, none)
	e.want(true, 1000, "challenge", 4)
	e.want(false, 1000, "challenge", 8)
	e.want(false, 1000, "challenge", 3)
	election(4, none, 3).want(false, 1000, "challenge", 4) // one of three is equality
	election(4, 4, 4).want(true, 1000, "challenge", 4)
	// CL12: two voters approve project 0 of the winners and project 2. Neither
	// {2} nor {0, 2} passes. With 2 alone on their ballots {2} does, see above.
	e = election(5, 5, 3)
	e.want(false, 1000, "challenge", 4)
	e.want(false, 1000, "challenge", 5)
	// A voter for both winners supports no challenge at all.
	e = election(15, 15, 15)
	for proposal := range uint64(16) {
		e.want(false, 1000, "challenge", proposal)
	}
}
