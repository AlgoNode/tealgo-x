package test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/AlgoNode/tealgo/compiler"
	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

// stage is an example with its people. It knows what everybody should have.
type stage struct {
	boxed
	n     *tealtest.Node
	owner crypto.Account // of the application
	who   []crypto.Account
	want  map[types.Address]uint64 // microAlgos
}

func newStage(t *testing.T, a boxed, n *tealtest.Node, people int) *stage {
	t.Helper()
	x := &stage{boxed: a, n: n, owner: a.from, want: map[types.Address]uint64{}}
	x.who = append(x.who, a.from)
	for range people {
		x.who = append(x.who, n.Account(t, 100_000_000))
	}
	x.settle(t)
	return x
}

// settle takes the balances of now as those that everybody should have.
func (x *stage) settle(t *testing.T) {
	t.Helper()
	for _, a := range x.who {
		x.want[a.Address] = x.n.Balance(t, a.Address)
	}
}

const callFee = 4000

// act is a call that is refused with a text, or changes the balance of the caller
// by gain besides the fees. A payment of paid goes before it if that is not nil.
func (x *stage) act(t *testing.T, want string, from crypto.Account, gain int64, about []uint64, boxes [][]byte, method string, args ...any) any {
	t.Helper()
	a, fees := x.boxed, uint64(callFee)
	a.from = from
	p := a.params(t, boxes, method, args...)
	p.ForeignAssets = about
	for _, w := range x.who {
		if w.Address != from.Address && len(p.ForeignAccounts) < 2 && len(boxes) < 5 {
			p.ForeignAccounts = append(p.ForeignAccounts, w.Address.String())
		}
	}
	p.SuggestedParams.Fee = callFee
	if method == "" {
		p.OnComplete = types.DeleteApplicationOC
	}
	for _, arg := range args {
		if tx, ok := arg.(transaction.TransactionWithSigner); ok {
			fees += uint64(tx.Txn.Fee)
			gain -= int64(tx.Txn.Amount)
		}
	}
	r, err := a.Send(p)
	if text := refusal(t, err); text != want {
		t.Fatalf("WRONG example %q: refused with %q, want %q", method, text, want)
	}
	if want == "" {
		x.want[from.Address] += uint64(gain) - fees
	}
	for i, w := range x.who {
		if got := x.n.Balance(t, w.Address); got != x.want[w.Address] {
			t.Fatalf("WRONG example %q: account %d has %d, want %d", method, i, got, x.want[w.Address])
		}
	}
	return r.ReturnValue
}

func (x *stage) pay(t *testing.T, from crypto.Account, amount uint64) transaction.TransactionWithSigner {
	return x.n.Payment(t, from, x.Address(), amount)
}

// TestExampleAuction runs auctions with random bids until everybody has what is
// his, to the unit, and the application is gone.
func TestExampleAuction(t *testing.T) {
	const reserve = 200_000 + 2*totalBalance + 2*debtBalance
	const mine = "nothing is owed"
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		r := rand.New(rand.NewPCG(uint64(version), 21))
		for round := range 4 {
			maker := n.Account(t, 100_000_000)
			id := n.Asset(t, maker, 1)
			lowest := []uint64{1, 10, 1_000_000, 5}[round]
			until := n.Now(t) + 5000
			a := create(t, n, version, "examples/auction.go", 0, id, lowest, until)
			n.Execute(t, n.Transfer(t, a.from, a.from.Address, id, 0))
			n.Execute(t, n.Transfer(t, maker, a.from.Address, id, 1))
			x := newStage(t, a, n, 4)
			seller := x.owner
			ids := []uint64{id}
			owes := func(asset uint64, who crypto.Account) [][]byte {
				return [][]byte{owedBox(debt{asset, who.Address}), totalBox(asset)}
			}
			both := [][]byte{totalBox(0), totalBox(id)}

			x.act(t, "only the seller", x.who[1], 0, ids, nil, "setup", x.pay(t, x.who[1], reserve))
			x.act(t, "wrong sender", seller, 0, ids, nil, "setup", x.pay(t, x.who[1], reserve))
			x.act(t, "the boxes need more", seller, 0, ids, nil, "setup", x.pay(t, seller, reserve-1))
			x.act(t, "", seller, 0, ids, nil, "setup", x.pay(t, seller, reserve))
			x.act(t, "not running", x.who[1], 0, nil, owes(0, x.who[1]), "bid", x.pay(t, x.who[1], 5_000_000))
			x.act(t, "not running", x.who[1], 0, nil, owes(0, x.who[1]), "settle")
			x.act(t, "wrong amount", seller, 0, ids, nil, "start", n.Transfer(t, seller, a.Address(), id, 0))
			start := n.Transfer(t, seller, a.Address(), id, 1)
			a.from = x.who[2] // anybody can make the call that follows the transfer
			if _, err := a.Send(a.params(t, nil, "start", start)); err != nil {
				t.Fatal("WRONG start: ", err)
			}
			x.settle(t)
			x.act(t, "started already", seller, 0, ids, nil, "start", n.Transfer(t, seller, a.Address(), id, 0))

			highest, best := uint64(0), -1
			owed := map[int]uint64{} // with the deposits
			bids := 25
			if round == 3 {
				bids = 0 // nobody comes
			}
			for range bids {
				i := 1 + r.IntN(4)
				who := x.who[i]
				if r.IntN(4) == 0 {
					amount, any := owed[i]
					want := ""
					if !any {
						want = mine
					}
					x.act(t, want, who, int64(amount), nil, owes(0, who), "take", 0)
					delete(owed, i)
					continue
				}
				next := lowest
				if highest > 0 {
					next = highest + max(highest/20, 1)
				}
				got := x.act(t, "", who, 0, nil, nil, "next")
				if pair := got.([]any); pair[0] != next || pair[1] != uint64(debtBalance) {
					t.Fatalf("WRONG next: %v, want %d", got, next)
				}
				boxes := [][]byte{totalBox(0)}
				if best >= 0 {
					boxes = owes(0, x.who[best])
				}
				if r.IntN(3) == 0 {
					x.act(t, "too low", who, 0, nil, boxes, "bid", x.pay(t, who, next+debtBalance-1))
					other := x.who[1+i%4]
					x.act(t, "wrong sender", who, 0, nil, boxes, "bid", x.pay(t, other, next+debtBalance))
				}
				if best >= 0 && r.IntN(3) == 0 { // the bidder looked before somebody else was faster
					x.act(t, "trap at claimsOwed.GetOr(debt, 0)", who, 0, nil, owes(0, x.who[1+best%4]), "bid", x.pay(t, who, next+debtBalance))
				}
				// The first bid is long before the end and does not move it.
				if at := until - 1 - r.Uint64N(1200); at > n.Now(t) && best >= 0 {
					n.Until(t, at)
				}
				x.act(t, "still open", who, 0, nil, owes(0, seller), "settle")
				bid := next + r.Uint64N(next/10+2)
				x.act(t, "", who, 0, nil, boxes, "bid", x.pay(t, who, bid+debtBalance))
				if best >= 0 {
					owed[best] += highest + debtBalance
				}
				highest, best = bid, i
				until = max(until, n.Now(t)+600)
				if a.Global(t, "until") != until {
					t.Fatalf("WRONG bid: the end is %v, want %d", a.Global(t, "until"), until)
				}
			}
			x.act(t, "not settled", seller, 0, ids, both, "")
			n.Until(t, until)
			x.act(t, "too late", x.who[1], 0, nil, owes(0, x.who[1]), "bid", x.pay(t, x.who[1], 20_000_000))
			winner := seller
			if best >= 0 {
				winner = x.who[best]
			}
			x.act(t, "", x.who[3], 0, ids, append(owes(id, winner), owes(0, seller)...), "settle")
			x.act(t, "not running", x.who[3], 0, ids, append(owes(id, winner), owes(0, seller)...), "settle")
			x.act(t, "somebody is owed", seller, 0, ids, both, "")
			if best >= 0 {
				x.act(t, mine, seller, 0, ids, owes(id, seller), "take", id)
				n.Execute(t, n.Transfer(t, winner, winner.Address, id, 0))
				x.want[winner.Address] -= 1000
				x.act(t, "", winner, debtBalance, ids, owes(id, winner), "take", id)
				x.act(t, "", seller, int64(highest), nil, owes(0, seller), "take", 0)
			} else {
				x.act(t, "", seller, 0, ids, owes(id, seller), "take", id)
			}
			if n.Units(t, winner.Address, id) != 1 {
				t.Fatal("WRONG take: the winner does not have the NFT")
			}
			for i := range x.who {
				if amount, any := owed[i]; any {
					x.act(t, "somebody is owed", seller, 0, ids, both, "")
					x.act(t, "", x.who[i], int64(amount), nil, owes(0, x.who[i]), "take", 0)
				}
			}
			x.act(t, "only the seller", x.who[1], 0, ids, both, "")
			x.act(t, "", seller, reserve, ids, both, "")
			if got := n.Balance(t, a.Address()); got != 0 {
				t.Fatalf("WRONG delete: %d microAlgos are stuck", got)
			}
		}

		// Rules, and an asset that somebody controls.
		seller := n.Account(t, 100_000_000)
		make := func(freeze, clawback string) uint64 {
			tx, err := transaction.MakeAssetCreateTxn(seller.Address.String(), nil, must[types.SuggestedParams](t)(n.Algod.SuggestedParams().Do(t.Context())),
				1, 0, false, "", "", freeze, clawback, "N", "N", "", "")
			if err != nil {
				t.Fatal(err)
			}
			ids := n.Execute(t, transaction.TransactionWithSigner{Txn: tx, Signer: transaction.BasicAccountTransactionSigner{Account: seller}})
			info, _, err := n.Algod.PendingTransactionInformation(ids[0]).Do(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			return info.AssetIndex
		}
		for _, id := range []uint64{make(seller.Address.String(), ""), make("", seller.Address.String())} {
			x := newStage(t, create(t, n, version, "examples/auction.go", 0, id, 5, n.Now(t)+100), n, 0)
			x.act(t, "somebody controls the asset", x.owner, 0, []uint64{id}, nil, "setup", x.pay(t, x.owner, reserve))
			for _, rules := range [][]any{{id, 0, n.Now(t) + 100}, {id, 5, n.Now(t)}} {
				if _, err := n.Create(x.Contract, x.owner, "create", rules...); refusal(t, err) != "bad rules" {
					t.Fatalf("WRONG create: %v for %v", err, rules)
				}
			}
		}
	})
}

// TestExampleSizes needs the sizes that the README names.
func TestExampleSizes(t *testing.T) {
	readme := string(must[[]byte](t)(os.ReadFile("../examples/README.md")))
	for _, name := range []string{"auction.go", "royalty.go"} {
		size := len(tealtest.BuildWith(t, "../examples/"+name, compiler.Options{AVM: 14}).Files["approval.bin"])
		if other := len(tealtest.BuildWith(t, "../examples/"+name, compiler.Options{AVM: 13}).Files["approval.bin"]); other != size {
			t.Errorf("%s has %d bytes on AVM 13 and %d on AVM 14", name, other, size)
		}
		_, text, _ := strings.Cut(readme, "\n## "+name+"\n")
		text, _, _ = strings.Cut(text, "\n## ")
		if want := fmt.Sprintf(" %d,%03d bytes on AVM 13 and 14.", size/1000, size%1000); !strings.Contains(text, want) {
			t.Errorf("the README does not say%s in the part about %s", want, name)
		}
	}
}

// TestExampleRoyalty sells NFTs from hand to hand and compares every balance.
func TestExampleRoyalty(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		const rate = 750
		artist := n.Account(t, 1_000_000)
		a := create(t, n, version, "examples/royalty.go", 1_000_000, rate, artist.Address[:])
		x := newStage(t, a, n, 3)
		owner := x.owner
		royalties := [][]byte{owedBox(debt{0, artist.Address}), totalBox(0)}
		// Nobody knows the ID before the block, so the call can name nothing by it.
		id := x.act(t, "", owner, 0, nil, royalties, "mint", "Name", "N", "ipfs://x").(uint64)
		ids := []uint64{id}
		all := append([][]byte{boxO(id)}, royalties...)
		join := func(i int) {
			t.Helper()
			n.Execute(t, n.Transfer(t, x.who[i], x.who[i].Address, id, 0))
			x.want[x.who[i].Address] -= 1000
		}
		has := func(i int) {
			t.Helper()
			if n.Units(t, x.who[i].Address, id) != 1 {
				t.Fatalf("WRONG royalty: account %d does not hold the NFT", i)
			}
		}
		join(1)
		join(2)
		x.act(t, "only the owner", x.who[1], 0, ids, all, "deliver", id, x.who[1].Address[:])
		x.act(t, "only the owner", x.who[1], 0, ids, all, "mint", "a", "b", "c")
		other := n.Asset(t, x.who[3], 1)
		x.want[x.who[3].Address] -= 1000
		x.act(t, "not ours", owner, 0, []uint64{other}, [][]byte{boxO(other)}, "deliver", other, x.who[1].Address[:])
		x.act(t, "", owner, 0, ids, all, "deliver", id, x.who[1].Address[:])
		has(1)
		var alone transaction.AtomicTransactionComposer
		if err := alone.AddTransaction(n.Transfer(t, x.who[1], x.who[2].Address, id, 1)); err != nil {
			t.Fatal(err)
		}
		if _, err := alone.Execute(n.Algod, t.Context(), 4); err == nil || !strings.Contains(err.Error(), "frozen") {
			t.Fatal("WRONG royalty: the holder moved the NFT without a sale")
		}
		x.act(t, "the seller does not hold it", x.who[2], 0, ids, all, "offer", id, 100, x.pay(t, x.who[2], offerBox))
		x.act(t, "no price", x.who[1], 0, ids, all, "offer", id, 0, x.pay(t, x.who[1], offerBox))
		x.act(t, "wrong amount", x.who[1], 0, ids, all, "offer", id, 100, x.pay(t, x.who[1], offerBox-1))
		x.act(t, "not ours", x.who[3], 0, []uint64{other}, [][]byte{boxO(other)}, "offer", other, 100, x.pay(t, x.who[3], offerBox))
		// 0 stands for the first asset of the call, which is ours.
		x.act(t, "not ours", x.who[1], 0, ids, [][]byte{boxO(0)}, "offer", 0, 100, x.pay(t, x.who[1], offerBox))
		x.act(t, "no offer", x.who[2], 0, ids, all, "buy", id, x.pay(t, x.who[2], 100))

		r := rand.New(rand.NewPCG(uint64(version), 31))
		holder, due := 1, uint64(0)
		for range 8 {
			next := 3 - holder
			price := []uint64{1, 13, 14, 1_000_000, r.Uint64N(9_000_000) + 1}[r.IntN(5)]
			x.act(t, "", x.who[holder], 0, ids, all, "offer", id, 5, x.pay(t, x.who[holder], offerBox))
			x.act(t, "", x.who[holder], offerBox, ids, all, "offer", id, price, x.pay(t, x.who[holder], offerBox))
			x.act(t, "not your offer", x.who[next], 0, ids, all, "withdraw", id)
			if r.IntN(2) == 0 {
				x.act(t, "", x.who[holder], offerBox, ids, all, "withdraw", id)
				x.act(t, "no offer", x.who[next], 0, ids, all, "buy", id, x.pay(t, x.who[next], price))
				x.act(t, "", x.who[holder], 0, ids, all, "offer", id, price, x.pay(t, x.who[holder], offerBox))
			}
			x.act(t, "wrong amount", x.who[next], 0, ids, all, "buy", id, x.pay(t, x.who[next], price-1))
			royalty := price * rate / 10_000
			x.want[x.who[holder].Address] += price - royalty + offerBox
			if got := x.act(t, "", x.who[next], 0, ids, all, "buy", id, x.pay(t, x.who[next], price)); got != royalty {
				t.Fatalf("WRONG buy: a royalty of %v, want %d", got, royalty)
			}
			due += royalty
			holder = next
			has(holder)
		}
		before := n.Balance(t, artist.Address)
		p := x.params(t, royalties, "royalties")
		p.ForeignAccounts, p.SuggestedParams.Fee = []string{artist.Address.String()}, 2000
		r1, err := x.Send(p)
		if err != nil || r1.ReturnValue != due || n.Balance(t, artist.Address) != before+due {
			t.Fatalf("WRONG royalties: %v %v, want %d", r1.ReturnValue, err, due)
		}
		x.settle(t)

		// The holder offers it and gives it back to the contract. The next holder
		// can make an offer of his own.
		x.act(t, "", x.who[holder], 0, ids, all, "offer", id, 9, x.pay(t, x.who[holder], offerBox))
		back := n.Transfer(t, x.who[holder], a.Address(), id, 0)
		back.Txn.AssetCloseTo = a.Address()
		n.Execute(t, back)
		x.want[x.who[holder].Address] -= 1000
		next := 3 - holder
		x.act(t, "the seller does not hold it", x.who[next], 0, ids, all, "buy", id, x.pay(t, x.who[next], 9))
		x.want[x.who[holder].Address] += offerBox // the old offer ends
		x.act(t, "", owner, 0, ids, all, "deliver", id, x.who[next].Address[:])
		has(next)
		x.act(t, "", x.who[next], 0, ids, all, "offer", id, 10, x.pay(t, x.who[next], offerBox))
		x.act(t, "", x.who[next], offerBox, ids, all, "withdraw", id)

		x.act(t, "only the owner", x.who[1], 0, nil, [][]byte{totalBox(0)}, "spare")
		least := uint64(100_000 + 100_000 + debtBalance + totalBalance)
		x.act(t, "", owner, int64(n.Balance(t, a.Address())-least), nil, [][]byte{totalBox(0)}, "spare")
		for _, rules := range []struct {
			rate uint64
			to   types.Address
			want string
		}{{10_000, artist.Address, "nothing would be left for the seller"}, {5, types.Address{}, "nobody would get the royalty"}} {
			if _, err := n.Create(x.Contract, owner, "create", rules.rate, rules.to[:]); refusal(t, err) != rules.want {
				t.Fatalf("WRONG create: %v, want %q", err, rules.want)
			}
		}
	})
}

const offerBox = 2500 + 400*49

func boxO(id uint64) []byte { return append([]byte("o"), be(id)...) }

// gallery is the example royalty with one NFT, delivered to account 1.
type gallery struct {
	*stage
	*testing.T
	artist crypto.Account
	id     uint64
}

func openGallery(t *testing.T, n *tealtest.Node, version int, funds uint64) *gallery {
	t.Helper()
	artist := n.Account(t, 1_000_000)
	a := create(t, n, version, "examples/royalty.go", funds, 750, artist.Address[:])
	g := &gallery{stage: newStage(t, a, n, 2), T: t, artist: artist}
	g.id = g.do("", g.owner, 0, "mint", "Name", "N", "ipfs://x").(uint64)
	g.join(1)
	g.join(2)
	g.do("", g.owner, 0, "deliver", g.id, g.who[1].Address[:])
	return g
}

func (g *gallery) do(want string, from crypto.Account, gain int64, method string, args ...any) any {
	g.Helper()
	boxes := [][]byte{owedBox(debt{0, g.artist.Address}), totalBox(0)}
	var ids []uint64
	if g.id != 0 {
		ids, boxes = []uint64{g.id}, append(boxes, boxO(g.id))
	}
	return g.act(g.T, want, from, gain, ids, boxes, method, args...)
}

func (g *gallery) join(i int) {
	g.Helper()
	g.n.Execute(g.T, g.n.Transfer(g.T, g.who[i], g.who[i].Address, g.id, 0))
	g.want[g.who[i].Address] -= 1000
}

// back returns the NFT to the contract.
func (g *gallery) back(i int) {
	g.Helper()
	back := g.n.Transfer(g.T, g.who[i], g.Address(), g.id, 0)
	back.Txn.AssetCloseTo = g.Address()
	g.n.Execute(g.T, back)
	g.want[g.who[i].Address] -= 1000
}

// sell brings the NFT from one account to another.
func (g *gallery) sell(from, to int, price uint64) {
	g.Helper()
	g.do("", g.who[from], 0, "offer", g.id, price, g.pay(g.T, g.who[from], offerBox))
	g.want[g.who[from].Address] += price - price*750/10_000 + offerBox
	g.do("", g.who[to], 0, "buy", g.id, g.pay(g.T, g.who[to], price))
}

// royalties pays the artist, whose balance is not one of the stage.
func (g *gallery) royalties(want uint64) {
	g.Helper()
	before := g.n.Balance(g.T, g.artist.Address)
	p := g.params(g.T, [][]byte{owedBox(debt{0, g.artist.Address}), totalBox(0)}, "royalties")
	p.ForeignAccounts, p.SuggestedParams.Fee = []string{g.artist.Address.String()}, 2000
	if _, err := g.Send(p); err != nil || g.n.Balance(g.T, g.artist.Address) != before+want {
		g.Fatalf("WRONG royalties: %q, %d came, want %d", refusal(g.T, err), g.n.Balance(g.T, g.artist.Address)-before, want)
	}
	g.settle(g.T)
}

// TestExampleRoyaltyReserve: neither Spare nor Mint takes the Algos that are
// owed or that the next sale needs for the boxes of its debt.
func TestExampleRoyaltyReserve(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		const base, nft, debts = 100_000, 100_000, debtBalance + totalBalance
		g := openGallery(t, n, version, base+nft+debts)
		g.do("", g.owner, 0, "spare")
		g.sell(1, 2, 14) // before the first royalty
		g.do("", g.owner, 0, "spare")
		g.royalties(1)
		g.do("", g.owner, 0, "spare")
		g.sell(2, 1, 100) // after everything was paid
		n.Pay(t, g.Address(), 5000)
		g.do("", g.owner, 5000, "spare") // beside a debt
		g.sell(1, 2, 2_000_000)
		const more = "the application needs more Algos"
		g.do(more, g.owner, 0, "mint", "Name", "N", "ipfs://x") // 150,007 are there, for the artist
		n.Pay(t, g.Address(), nft-1)
		g.do(more, g.owner, 0, "mint", "Name", "N", "ipfs://x")
		n.Pay(t, g.Address(), 1)
		g.do("", g.owner, 0, "mint", "Name", "N", "ipfs://x")
		g.do("", g.owner, 0, "spare")
		g.royalties(150_007)
		n.Pay(t, g.Address(), nft-1)
		g.do(more, g.owner, 0, "mint", "Name", "N", "ipfs://x")
		g.do("", g.owner, nft-1, "spare")
		g.sell(2, 1, 14)
	})
}

// TestExampleRoyaltyReturned gives an NFT back while there is an offer for it, and
// gets it once more. Nobody can buy it for the old price then.
func TestExampleRoyaltyReturned(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		g := openGallery(t, n, version, 1_000_000)
		seller, buyer := g.who[1], g.who[2]
		g.do("", seller, 0, "offer", g.id, 100, g.pay(t, seller, offerBox))
		g.back(1)
		g.join(1)
		g.want[seller.Address] += offerBox // he paid for the box
		g.do("", g.owner, 0, "deliver", g.id, seller.Address[:])
		g.do("no offer", buyer, 0, "buy", g.id, g.pay(t, buyer, 100))
		if g.box(t, boxO(g.id)) != nil {
			t.Fatal("WRONG deliver: the offer is still there")
		}
		g.sell(1, 2, 200)

		// An account that is gone cannot get the Algos, and holds nobody up.
		g.do("", buyer, 0, "offer", g.id, 100, g.pay(t, buyer, offerBox))
		g.back(2)
		last := n.Payment(t, buyer, g.owner.Address, 0)
		last.Txn.CloseRemainderTo = g.owner.Address
		n.Execute(t, last)
		g.settle(t)
		g.do("", g.owner, 1_000_000-200_000-debtBalance-totalBalance, "spare")
		g.join(1)
		g.do("", g.owner, 0, "deliver", g.id, seller.Address[:])
		g.do("", g.owner, offerBox, "spare")
		g.do("no offer", seller, 0, "buy", g.id, g.pay(t, seller, 100))
	})
}
