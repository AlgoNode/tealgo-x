package test

import (
	"bytes"
	"crypto/sha512"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

const (
	debtBalance  = 2500 + 400*(8+40+8)
	totalBalance = 2500 + 400*(8+8+8)
	pageBalance  = 2500 + 400*(8+16+256)
	pageSize     = 2048
)

type debt struct {
	id  uint64
	who types.Address
}

type entry struct{ list, index uint64 }

func owedBox(d debt) []byte { return slices.Concat([]byte("claims_o"), be(d.id), d.who[:]) }

func totalBox(id uint64) []byte { return append([]byte("claims_t"), be(id)...) }

func pageBox(e entry) []byte {
	return slices.Concat([]byte("claims_d"), be(e.list), be(e.index/pageSize))
}

// ledgerOf is what package claims should know: the debts one by one and the
// entries that are used. The totals and pages follow from them.
type ledgerOf struct {
	owed map[debt]uint64
	used map[entry]bool
}

func (l *ledgerOf) total(id uint64) (sum uint64) {
	for d, amount := range l.owed {
		if d.id == id {
			sum += amount
		}
	}
	return sum
}

// boxes is every box with its contents.
func (l *ledgerOf) boxes() map[string][]byte {
	all := map[string][]byte{}
	for d, amount := range l.owed {
		all[string(owedBox(d))] = be(amount)
		all[string(totalBox(d.id))] = be(l.total(d.id))
	}
	for e := range l.used {
		page := all[string(pageBox(e))]
		if page == nil {
			page = make([]byte, pageSize/8)
			all[string(pageBox(e))] = page
		}
		page[e.index%pageSize/8] |= 0x80 >> (e.index % 8)
	}
	return all
}

// TestClaims runs random calls against the model and compares every box.
func TestClaims(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "claims/testdata/library.go", 100_000_000)
		l := &ledgerOf{owed: map[debt]uint64{}, used: map[entry]bool{}}
		r := rand.New(rand.NewPCG(uint64(version), 11))
		ids := []uint64{0, 1, full}
		whos := []types.Address{{}, a.from.Address, a.Address(), {31: 1}}
		indices := []uint64{0, 1, 7, 8, 2047, 2048, 2049, 4095, full, full - 2047, full - 2048}
		verify := func(what string) {
			t.Helper()
			want, names := l.boxes(), must[[][]byte](t)(a.boxes())
			if len(names) != len(want) {
				t.Fatalf("WRONG claims.%s: %d boxes, want %d", what, len(names), len(want))
			}
			balance := uint64(100_000)
			for name, value := range want {
				if got := a.box(t, []byte(name)); !bytes.Equal(got, value) {
					t.Fatalf("WRONG claims.%s: box %q is %x, want %x", what, name, got, value)
				}
				switch name[7] {
				case 'o':
					balance += debtBalance
				case 't':
					balance += totalBalance
				default:
					balance += pageBalance
				}
			}
			info, err := n.Algod.AccountInformation(a.Address().String()).Do(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if info.MinBalance != balance {
				t.Fatalf("WRONG claims.%s: minimum balance %d, want %d", what, info.MinBalance, balance)
			}
		}
		do := func(want string, boxes [][]byte, result any, method string, args ...any) {
			t.Helper()
			got, text := a.call(t, boxes, method, args...)
			name := string(method[0]-32) + method[1:]
			if text != want {
				t.Fatalf("WRONG claims.%s: refused with %q, want %q for %v", name, text, want, args)
			}
			if want == "" && result != nil && got != result {
				t.Fatalf("WRONG claims.%s: %v, want %v for %v", name, got, result, args)
			}
			verify(name)
		}
		for range 250 {
			d := debt{ids[r.IntN(len(ids))], whos[r.IntN(len(whos))]}
			e := entry{[]uint64{0, 1, full}[r.IntN(3)], indices[r.IntN(len(indices))]}
			debts, page := [][]byte{owedBox(d), totalBox(d.id)}, [][]byte{pageBox(e)}
			switch r.IntN(9) {
			case 0, 1, 2:
				free := full - l.total(d.id)
				amount := []uint64{0, 1, r.Uint64N(1000), free, free/2 + 1}[r.IntN(5)]
				if free < full && r.IntN(4) == 0 {
					amount = free + 1
				}
				want := ""
				if amount > free {
					want = "more owed than a uint64 can hold"
				} else if amount > 0 {
					l.owed[d] += amount
				}
				do(want, debts, nil, "owe", d.id, d.who, amount)
			case 3, 4:
				amount, known := l.owed[d]
				want := ""
				if !known {
					want = "nothing is owed"
				}
				delete(l.owed, d)
				do(want, debts, amount, "take", d.id, d.who)
			case 5, 6:
				want := ""
				if l.used[e] {
					want = "claimed already"
				}
				l.used[e] = true
				do(want, page, nil, "once", e.list, e.index)
			case 7:
				if r.IntN(3) == 0 {
					maps.DeleteFunc(l.used, func(o entry, _ bool) bool { return bytes.Equal(pageBox(o), page[0]) })
					do("", page, nil, "forget", e.list, e.index/pageSize)
				}
			case 8:
				do("", debts, l.owed[d], "owed", d.id, d.who)
				do("", debts, l.total(d.id), "total", d.id)
				do("", page, l.used[e], "used", e.list, e.index)
			}
		}
		got, _ := a.call(t, nil, "balances")
		if want := []any{uint64(debtBalance), uint64(totalBalance), uint64(pageBalance)}; !slices.Equal(got.([]any), want) {
			t.Fatalf("WRONG claims.Owe: the boxes cost %v, want %v", got, want)
		}
	})
}

// TestClaimsFree compares what is free with the account on the ledger.
func TestClaimsFree(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "claims/testdata/library.go", 1_000_000)
		id := n.Asset(t, a.from, 1000)
		owes := map[uint64]uint64{}
		free := func(id, want uint64) {
			t.Helper()
			p := a.params(t, [][]byte{totalBox(id)}, "free", id)
			p.ForeignAssets = []uint64{id}
			if id == 0 {
				p.ForeignAssets = nil
			}
			r, err := a.Send(p)
			if text := refusal(t, err); text != "" || r.ReturnValue != want {
				t.Fatalf("WRONG claims.Free: %v %q, want %d of %d", r.ReturnValue, text, want, id)
			}
		}
		owe := func(id, amount uint64) {
			t.Helper()
			d := debt{id, a.from.Address}
			if _, text := a.call(t, [][]byte{owedBox(d), totalBox(id)}, "owe", id, d.who, amount); text != "" {
				t.Fatal("WRONG claims.Owe: ", text)
			}
			owes[id] += amount
		}
		free(0, 900_000)
		free(id, 0) // not opted in
		p := a.params(t, nil, "setup", id)
		p.ForeignAssets, p.SuggestedParams.Fee = []uint64{id}, 2000
		if _, err := a.Send(p); err != nil {
			t.Fatal(err)
		}
		n.Execute(t, n.Transfer(t, a.from, a.Address(), id, 500))
		free(id, 500)
		owe(id, 200)
		free(id, 300)
		owe(id, 300)
		free(id, 0)
		owe(id, 1) // more than there is
		free(id, 0)
		free(0, 800_000-debtBalance-totalBalance)
		owe(0, 1000)
		free(0, 800_000-2*(debtBalance+totalBalance)-1000)
	})
}

// TestClaimsTogether has an asset that two packages owe. Free knows only one of
// them, so it calls the rewards of others free. Sweep subtracts them.
func TestClaimsTogether(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		const streamed, owed, more = 10_000, 2_000, 500
		a := create(t, n, version, "claims/testdata/together.go", 1_000_000)
		boss, member := a.from, n.Account(t, 1_000_000)
		id := n.Asset(t, boss, 1_000_000)
		n.Execute(t, n.Transfer(t, member, member.Address, id, 0))
		call := func(from crypto.Account, want any, method string, args ...any) {
			t.Helper()
			a.from = from
			d := debt{id, member.Address}
			p := a.params(t, append(names(0, member.Address), owedBox(d), totalBox(id)), method, args...)
			p.ForeignAssets, p.SuggestedParams.Fee = []uint64{id}, 2000
			r, err := a.Send(p)
			if text := refusal(t, err); text != "" || r.ReturnValue != want {
				t.Fatalf("WRONG together: %s gives %v %q, want %v", method, r.ReturnValue, text, want)
			}
		}
		call(boss, nil, "setup", id)
		n.Execute(t, n.Transfer(t, boss, a.Address(), id, streamed+owed+more))
		call(boss, nil, "add", member.Address[:], 1)
		call(boss, nil, "stream", streamed, 100)
		call(boss, nil, "owe", id, member.Address[:], owed)
		call(boss, uint64(streamed+more), "free", id) // 10,000 of them belong to the member
		call(boss, uint64(more), "sweep", id)
		call(boss, uint64(0), "sweep", id)
		n.Until(t, n.Now(t)+100)
		call(member, uint64(streamed), "reward", id)
		call(member, uint64(owed), "take", id)
		if got := n.Units(t, member.Address, id); got != streamed+owed || n.Units(t, a.Address(), id) != 0 {
			t.Fatalf("WRONG together: the member has %d", got)
		}
	})
	contains(t, "../claims/README.md", "../claims/testdata/together.go", "\tfree := claims.Free(id)\n\tfree -= min(free, rewards.Unpaid(pool))\n\tsend.Asset(id, txn.Sender, free, 0)\n")
}

// contains needs the same lines in a README and in the contract that is tested.
func contains(t *testing.T, readme, contract, lines string) {
	t.Helper()
	for _, file := range []string{readme, contract} {
		if !strings.Contains(string(must[[]byte](t)(os.ReadFile(file))), lines) {
			t.Errorf("%s does not have these lines:\n%s", file, lines)
		}
	}
}

// tree is a Merkle tree over the list of an airdrop, filled up with empty leaves.
type tree [][][32]byte

type gift struct {
	who    types.Address
	amount uint64
}

func leaf(index uint64, g gift) [32]byte {
	return sha512.Sum512_256(slices.Concat([]byte{0}, be(index), g.who[:], be(g.amount)))
}

func grow(gifts []gift) tree {
	var row [][32]byte
	for i, g := range gifts {
		row = append(row, leaf(uint64(i), g))
	}
	for len(row)&(len(row)-1) != 0 {
		row = append(row, [32]byte{})
	}
	out := tree{row}
	for len(row) > 1 {
		var up [][32]byte
		for pair := range slices.Chunk(row, 2) {
			up = append(up, sha512.Sum512_256(slices.Concat([]byte{1}, pair[0][:], pair[1][:])))
		}
		out, row = append(out, up), up
	}
	return out
}

func (x tree) root() [32]byte { return x[len(x)-1][0] }

func (x tree) proof(i int) [][]byte {
	out := [][]byte{}
	for _, row := range x[:len(x)-1] {
		out = append(out, row[i^1][:])
		i /= 2
	}
	return out
}

// TestClaimsAirdrop runs the example until every unit is where it belongs.
func TestClaimsAirdrop(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		const given = 10_000
		owner := n.Account(t, 10_000_000)
		id := n.Asset(t, owner, 1_000_000)
		var people []crypto.Account
		for i := range 4 {
			people = append(people, n.Account(t, 5_000_000))
			if i != 1 { // this one has not opted in
				n.Execute(t, n.Transfer(t, people[i], people[i].Address, id, 0))
			}
		}
		gifts := []gift{{people[0].Address, 100}, {people[1].Address, 200}, {people[2].Address, 300}, {people[0].Address, 50}, {people[1].Address, 25}, {people[3].Address, 1000}, {people[3].Address, 0}}
		x := grow(gifts)
		root := x.root()
		until := n.Now(t) + 1000
		a := create(t, n, version, "claims/testdata/airdrop.go", 1_000_000, id, root[:], until)
		boss := a.from
		as := func(want string, from crypto.Account, about types.Address, method string, args ...any) any {
			t.Helper()
			a.from = from
			boxes := [][]byte{owedBox(debt{id, about}), totalBox(id), pageBox(entry{}), totalBox(0)}
			p := a.params(t, boxes, method, args...)
			p.ForeignAssets = []uint64{id}
			if about != from.Address {
				p.ForeignAccounts = []string{about.String()}
			}
			p.SuggestedParams.Fee = 3000
			r, err := a.Send(p)
			if text := refusal(t, err); text != want {
				t.Fatalf("WRONG airdrop: %s is refused with %q, want %q", method, text, want)
			}
			return r.ReturnValue
		}
		claim := func(want string, i int, g gift, proof [][]byte) {
			t.Helper()
			as(want, people[2], g.who, "claim", i, g.who[:], g.amount, proof)
		}
		later := func(want string, i int, g gift, proof [][]byte, from crypto.Account, amount uint64) {
			t.Helper()
			as(want, people[2], g.who, "claimLater", i, g.who[:], g.amount, proof, n.Payment(t, from, a.Address(), amount))
		}
		deposit := func(want uint64) {
			t.Helper()
			if got := as("", people[2], people[1].Address, "deposit", people[1].Address[:]); got != want {
				t.Fatalf("WRONG airdrop: a deposit of %v, want %d", got, want)
			}
		}
		as("only the owner", owner, owner.Address, "setup")
		as("", boss, boss.Address, "setup")
		n.Execute(t, n.Transfer(t, owner, a.Address(), id, given))

		claim("", 0, gifts[0], x.proof(0))
		claim("claimed already", 0, gifts[0], x.proof(0))
		claim("opt in first, or claim for later", 1, gifts[1], x.proof(1))
		deposit(debtBalance)
		later("wrong amount", 1, gifts[1], x.proof(1), people[2], debtBalance-1)
		later("wrong sender", 1, gifts[1], x.proof(1), people[0], debtBalance)
		later("not on the list", 1, gifts[1], x.proof(0), people[2], debtBalance)
		later("", 1, gifts[1], x.proof(1), people[2], debtBalance)
		claim("claimed already", 1, gifts[1], x.proof(1))
		deposit(0)
		later("claimed already", 1, gifts[1], x.proof(1), people[2], 0)
		later("", 4, gifts[4], x.proof(4), people[2], 0) // one box for both
		claim("", 3, gifts[3], x.proof(3))
		for _, wrong := range []struct {
			i     int
			g     gift
			proof [][]byte
		}{
			{2, gift{gifts[2].who, 301}, x.proof(2)}, {2, gift{people[3].Address, 300}, x.proof(2)}, {10, gifts[2], x.proof(2)},
			{2, gifts[2], x.proof(3)}, {2, gifts[2], x.proof(2)[:2]}, {2, gifts[2], nil}, {7, gift{}, x.proof(7)},
		} {
			claim("not on the list", wrong.i, wrong.g, wrong.proof)
		}
		// No box for nothing, so nobody pays for one. The entry can still be used up.
		later("there is nothing to claim", 6, gifts[6], x.proof(6), people[2], debtBalance)
		claim("", 6, gifts[6], x.proof(6))
		as("nothing is owed", people[0], people[0].Address, "take")
		as("trap at itxn.Submit(itxn.AssetTransfer{Asset: id, Receiver: to, Amount: amount, Fee: fee})", people[1], people[1].Address, "take") // still not opted in
		as("still open", boss, boss.Address, "close", 0, 1)
		n.Until(t, until-1)
		claim("", 2, gifts[2], x.proof(2))
		n.Until(t, until)
		claim("too late", 5, gifts[5], x.proof(5))
		later("too late", 5, gifts[5], x.proof(5), people[2], debtBalance)
		as("only the owner", people[2], people[2].Address, "close", 0, 1)
		n.Execute(t, n.Transfer(t, boss, boss.Address, id, 0))
		const left = given - 100 - 200 - 300 - 50 - 25
		if got := as("", boss, boss.Address, "close", 0, 1); got != uint64(left) {
			t.Fatalf("WRONG airdrop: %v came back, want %d", got, left)
		}
		if got := n.Balance(t, a.Address()); got != 200_000+debtBalance+totalBalance {
			t.Fatalf("WRONG airdrop: %d microAlgos are left", got)
		}
		n.Execute(t, n.Transfer(t, people[1], people[1].Address, id, 0))
		before := n.Balance(t, people[1].Address)
		if got := as("", people[1], people[1].Address, "take"); got != uint64(225) {
			t.Fatalf("WRONG airdrop: %v taken, want 225", got)
		}
		if got := n.Balance(t, people[1].Address); got != before-3000+debtBalance {
			t.Fatalf("WRONG airdrop: %d microAlgos after the claim, want the deposit back", got)
		}
		as("nothing is owed", people[1], people[1].Address, "take")
		for i, want := range []uint64{150, 225, 300, 0} {
			if got := n.Units(t, people[i].Address, id); got != want {
				t.Fatalf("WRONG airdrop: account %d has %d, want %d", i, got, want)
			}
		}
		as("", boss, boss.Address, "close", 0, 0)
		if n.Units(t, a.Address(), id) != 0 || n.Units(t, boss.Address, id) != left || n.Balance(t, a.Address()) != 200_000 {
			t.Fatalf("WRONG airdrop: %d units and %d microAlgos are stuck", n.Units(t, a.Address(), id), n.Balance(t, a.Address()))
		}
		if _, err := n.Create(a.Contract, boss, "create", id, root[:], n.Now(t)); refusal(t, err) != "over before it begins" {
			t.Fatalf("WRONG airdrop: created with a time that is over: %v", err)
		}
	})
}

// TestClaimsAirdropPages has entries on pages that are far away from each other.
// The owner gets the Algos of both boxes back, in calls with few references.
func TestClaimsAirdropPages(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		const first, far = 0, 500*pageSize + 1
		person := n.Account(t, 10_000_000)
		id := n.Asset(t, person, 1000)
		g := gift{person.Address, 5}
		leaves := [][32]byte{leaf(first, g), leaf(far, g)}
		root := sha512.Sum512_256(slices.Concat([]byte{1}, leaves[0][:], leaves[1][:]))
		until := n.Now(t) + 1000
		a := create(t, n, version, "claims/testdata/airdrop.go", 1_000_000, id, root[:], until)
		boss := a.from
		call := func(from crypto.Account, page uint64, method string, args ...any) {
			t.Helper()
			a.from = from
			p := a.params(t, [][]byte{pageBox(entry{index: page * pageSize}), totalBox(id), totalBox(0)}, method, args...)
			p.ForeignAssets, p.SuggestedParams.Fee = []uint64{id}, 3000
			if _, err := a.Send(p); err != nil {
				t.Fatalf("WRONG airdrop: %s of page %d: %s", method, page, refusal(t, err))
			}
		}
		call(boss, 0, "setup")
		n.Execute(t, n.Transfer(t, person, a.Address(), id, 10))
		call(person, 0, "claim", first, g.who[:], g.amount, [][]byte{leaves[1][:]})
		call(person, 500, "claim", far, g.who[:], g.amount, [][]byte{leaves[0][:]})
		n.Until(t, until)
		for i, page := range []uint64{500, 0} {
			call(boss, page, "close", page, 1)
			if got, want := n.Balance(t, a.Address()), uint64(200_000+(1-i)*pageBalance); got != want {
				t.Fatalf("WRONG airdrop: %d microAlgos after page %d, want %d", got, page, want)
			}
		}
	})
}

func TestClaimsCost(t *testing.T) {
	table := costs{}
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "claims/testdata/library.go", 1_000_000)
		table.add(version, "Bytes of the test contract with all functions", uint64(len(a.Files["approval.bin"])))
		one, two := debt{0, a.from.Address}, debt{0, a.Address()}
		run := func(name, method string, d debt, args ...any) {
			t.Helper()
			boxes := [][]byte{owedBox(d), totalBox(0), pageBox(entry{})}
			table.add(version, name, a.units(t, a.params(t, boxes, method, args...)))
			if _, text := a.call(t, boxes, method, args...); text != "" {
				t.Fatal(text)
			}
		}
		run("`Owe`, first one", "owe", one, 0, one.who, 100)
		run("`Owe`", "owe", one, 0, one.who, 100)
		run("`Owed`", "owed", one, 0, one.who)
		run("`Total`", "total", one, 0)
		run("`Free` of Algos", "free", one, 0)
		if _, text := a.call(t, [][]byte{owedBox(two), totalBox(0)}, "owe", 0, two.who, 1); text != "" {
			t.Fatal(text)
		}
		run("`Take`", "take", one, 0, one.who)
		run("`Take`, last one", "take", two, 0, two.who)
		run("`Once`, first of a page", "once", one, 0, 5)
		run("`Once`", "once", one, 0, 6)
		run("`Used`", "used", one, 0, 6)
		run("`Forget`", "forget", one, 0, 0)
	})
	table.check(t, "claims/README.md")
}
