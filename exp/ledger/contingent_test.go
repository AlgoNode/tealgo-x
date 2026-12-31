package ledger

import (
	"math"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
	"tealgo.dev/x/exp"
)

// ownerBox is the minimum balance of the box of one owner.
const ownerBox = 2500 + 400*(1+32+8)

func TestContingent(t *testing.T) {
	n := tealtest.Start(t)
	sender := n.Account(t, 200_000_000)
	other := n.Account(t, 10_000_000)
	c := build(t, "contingent")
	const price, bonus = 700, 100
	const top = uint64(math.MaxUint64)

	owners := make([]crypto.Account, 6)
	for i := range owners {
		owners[i] = n.Account(t, 5_000_000)
	}
	// The next call after a new book runs in round now.
	book := func(size, k, notice, rounds uint64) (application, uint64) {
		t.Helper()
		start := n.Round(t) + 2 + notice
		a := newApplication(t, n, c, sender, size, k, price, bonus, 550, start, rounds)
		a.boxes = func(a application, method string, args []any) []types.AppBoxReference {
			who := a.sender.Address
			switch method {
			case "enrollOwner", "release":
				who = args[0].(types.Address)
			case "accept", "claim":
			default:
				return nil
			}
			return []types.AppBoxReference{{Name: append([]byte("o"), who[:]...)}}
		}
		n.Pay(t, a.Address(), 100_000+(size+1)*ownerBox) // for one owner more than fits
		return a, start
	}
	destroy := func(a application) transaction.AddMethodCallParams {
		p := a.params(2000, "destroy")
		p.OnComplete = types.DeleteApplicationOC
		return p
	}
	// destroyed deletes the application and compares what the creator gets back.
	destroyed := func(a application, held uint64) {
		t.Helper()
		before := n.Balance(t, sender.Address)
		a.run(destroy(a))
		if got := n.Balance(t, sender.Address); got != before+held-2000 || n.Balance(t, a.Address()) != 0 {
			a.wrong("destroy", "the creator had %d and has %d, want %d more", before, got, held-2000)
		}
	}

	now := n.Round(t)
	draft := application{&tealtest.App{Contract: c, Node: n}, t, sender, nil}
	for _, v := range []struct {
		why string
		in  [7]uint64
	}{
		{"invalid roster", [7]uint64{6, 0, 700, 100, 550, now + 20, 12}},
		{"invalid roster", [7]uint64{6, 7, 700, 100, 550, now + 20, 12}},
		{"invalid roster", [7]uint64{65, 4, 700, 100, 550, now + 20, 12}},
		{"unsafe terms", [7]uint64{6, 4, 0, 1, 0, now + 20, 12}},
		{"unsafe terms", [7]uint64{6, 4, 700, 100, 600, now + 20, 12}},
		{"unsafe terms", [7]uint64{6, 4, 700, 100, 550, now + 20, 9}},
		{"too late", [7]uint64{6, 4, 700, 100, 550, now + 10_000_000, 100}},
		{"", [7]uint64{6, 4, 700, 100, 550, top, 12}},
		{"", [7]uint64{6, 4, top, 0, 0, now + 20, 12}},
	} {
		draft.refuse(v.why, 1000, "create", v.in[0], v.in[1], v.in[2], v.in[3], v.in[4], v.in[5], v.in[6])
	}

	for _, count := range []uint64{3, 4} {
		a, start := book(6, 4, 22, 14)
		as := func(who crypto.Account) application {
			u := a
			u.sender = who
			return u
		}
		as(other).refuse("roster closed", 1000, "enrollOwner", other.Address)
		a.refuse("roster closed", 1000, "enrollOwner", types.ZeroAddress)
		for i, who := range owners {
			a.want(uint64(i), 1000, "enrollOwner", who.Address)
			if i == 0 {
				a.refuse("duplicate owner", 1000, "enrollOwner", who.Address)
				a.refuse("too early", 1000, "finalize")
			}
		}
		a.has("create", "start", start)
		a.has("create", "deadline", start+14)
		a.refuse("roster closed", 1000, "enrollOwner", sender.Address)
		a.refuse("book open", 1000, "release", owners[0].Address)
		a.refused("boxes left", destroy(a))
		// Nobody can accept before the round that was fixed at the start.
		n.UntilRound(t, start-1)
		first := as(owners[5])
		first.refuse("book unavailable", 1000, "accept", 5)
		n.UntilRound(t, start)
		var accepted, claimed uint64
		for i := uint64(0); i < count; i++ {
			owner := 5 - i
			user := as(owners[owner])
			user.refuse("wrong owner", 1000, "accept", owner-1)
			want, ok := exp.ContingentAccept(accepted, 6, 4, owner)
			if !ok {
				t.Fatal(owner)
			}
			user.want(want, 1000, "accept", owner)
			accepted = want
			// The offer can still succeed. A bonus now would be one too many.
			user.refuse("book open", 1000, "claim", owner)
		}
		a.refuse("wrong owner", 1000, "accept", 0)
		if count == 3 {
			first.refuse("duplicate acceptance", 1000, "accept", 5)
			n.UntilRound(t, start+13)
			a.refuse("too early", 1000, "finalize")
			n.UntilRound(t, start+14)
		}
		as(owners[0]).refuse(map[bool]string{true: "book full", false: "book unavailable"}[count == 4], 1000, "accept", 0)
		as(other).want(count == 4, 1000, "finalize")
		as(owners[0]).refuse("book unavailable", 1000, "accept", 0)
		a.refuse("book unavailable", 1000, "finalize")
		as(owners[0]).refuse("absent or paid", 1000, "claim", 0)
		a.refuse("wrong owner", 1000, "claim", 5)
		a.refuse("unclaimed", 1000, "release", owners[5].Address)
		for i := uint64(0); i < count; i++ {
			owner := 5 - i
			user := as(owners[owner])
			next, want, ok := exp.ContingentClaim(true, accepted, claimed, 6, 4, owner, price, bonus)
			if !ok {
				t.Fatal(owner)
			}
			user.want(want, 1000, "claim", owner)
			claimed = next
			user.refuse("absent or paid", 1000, "claim", owner)
		}
		a.has("claim", "reserve", map[bool]uint64{true: 0, false: 2500}[count == 4])
		// Without boxes the whole balance goes back.
		for i, who := range owners {
			a.refused("boxes left", destroy(a))
			as(other).call(1000, "release", who.Address)
			a.refuse("no owner", 1000, "release", who.Address)
			a.has("release", "registered", uint64(5-i))
		}
		as(other).refused("creator", destroy(as(other)))
		destroyed(a, 100_000+7*ownerBox)
	}

	// An incomplete roster never opens. The balance is free after the deadline.
	a, start := book(2, 1, 13, 10)
	a.call(1000, "enrollOwner", owners[0].Address)
	n.UntilRound(t, start-10)
	a.want(uint64(1), 1000, "enrollOwner", owners[1].Address) // the last round for it
	a, start = book(2, 1, 13, 10)
	a.call(1000, "enrollOwner", owners[0].Address)
	n.UntilRound(t, start-9)
	a.refuse("too late", 1000, "enrollOwner", owners[1].Address)
	n.UntilRound(t, start)
	user := a
	user.sender = owners[0]
	user.refuse("book unavailable", 1000, "accept", 0)
	a.refuse("too early", 1000, "finalize")
	n.UntilRound(t, start+10)
	a.want(false, 1000, "finalize")
	a.call(1000, "release", owners[0].Address)
	destroyed(a, 100_000+3*ownerBox)

	// Without an owner there is nothing to wait for.
	a, _ = book(1, 1, 12, 10)
	destroyed(a, 100_000+2*ownerBox)

	a, start = book(64, 1, 80, 10)
	for i := range 63 {
		a.want(uint64(i), 1000, "enrollOwner", crypto.GenerateAccount().Address)
	}
	a.call(1000, "enrollOwner", other.Address)
	n.UntilRound(t, start)
	a.sender = other
	a.want(uint64(1)<<63, 1000, "accept", 63)
	a.want(true, 1000, "finalize")
	a.want(uint64(price), 1000, "claim", 63)
	a.call(1000, "release", other.Address)

	a.want(uint64(2800), 1000, "reserve", 4, price, bonus)
	a.want(uint64(300), 1000, "failureReserve", 4, bonus)
	a.want(top, 1000, "reserve", 2, 1, top)
	a.want(uint64(0), 1000, "failureReserve", 1, top)
	a.reject(1000, "failureReserve", 0, 1)
	a.reject(1000, "failureReserve", 65, 1)
	a.reject(1000, "failureReserve", 3, top/2+1)
	a.reject(1000, "reserve", 2, top/2+1, 1)
}
