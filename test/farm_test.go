package test

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

const (
	poolBalance   = 2500 + 400*(17+88)
	memberBalance = 2500 + 400*(49+40)
)

// field is the example farm with real assets next to the model.
type field struct {
	boxed
	*testing.T
	*income
	staked, reward uint64
	base           uint64 // microAlgos of the farm without members, enough for two assets
}

func openField(t *testing.T, n *tealtest.Node, version int, same bool) *field {
	t.Helper()
	assets := n.Account(t, 100_000_000)
	f := &field{T: t, income: newIncome(), staked: n.Asset(t, assets, full)}
	f.reward = f.staked
	if !same {
		f.reward = n.Asset(t, assets, full)
	}
	f.base = 100_000 + 200_000 + poolBalance
	f.boxed = create(t, n, version, "rewards/testdata/farm.go", f.base, f.staked, f.reward)
	f.fund(assets, f.from, 1<<62)
	if _, text := f.as(f.from, "setup"); text != "" {
		t.Fatal("WRONG farm: ", text)
	}
	return f
}

// fund opts an account in to both assets and gives it units of them.
func (f *field) fund(from, to crypto.Account, amount uint64) {
	f.Helper()
	n := f.Node()
	for _, id := range []uint64{f.staked, f.reward} {
		n.Execute(f.T, n.Transfer(f.T, to, to.Address, id, 0))
		n.Execute(f.T, n.Transfer(f.T, from, to.Address, id, amount))
		if f.staked == f.reward {
			return
		}
	}
}

func (f *field) Node() *tealtest.Node { return f.boxed.App.Node }

func (f *field) request(from crypto.Account, method string, args ...any) transaction.AddMethodCallParams {
	f.Helper()
	a := f.boxed
	a.from = from
	p := a.params(f.T, names(0, from.Address), method, args...)
	p.SuggestedParams.Fee = 6000
	p.ForeignAssets = []uint64{f.staked, f.reward}
	return p
}

func (f *field) as(from crypto.Account, method string, args ...any) (any, string) {
	f.Helper()
	r, err := f.Send(f.request(from, method, args...))
	return r.ReturnValue, refusal(f.T, err)
}

func (f *field) stakeCall(from crypto.Account, deposit, amount uint64) transaction.AddMethodCallParams {
	f.Helper()
	n := f.Node()
	return f.request(from, "stake", n.Payment(f.T, from, f.Address(), deposit), n.Transfer(f.T, from, f.Address(), f.staked, amount))
}

func (f *field) wants(got any, text string, want any, reason string) {
	f.Helper()
	if got != want || text != reason {
		f.Fatalf("WRONG farm: %v %q, want %v %q", got, text, want, reason)
	}
}

// solvent compares what the farm holds with what it owes, to the unit.
func (f *field) solvent() {
	f.Helper()
	n := f.Node()
	stake, owed := f.total().Uint64(), f.unpaid().Uint64()
	if f.staked == f.reward {
		stake += owed
		owed = stake
	}
	if got := n.Units(f.T, f.Address(), f.staked); got != stake {
		f.Fatalf("WRONG farm: the farm holds %d staked units and owes %d", got, stake)
	}
	if got := n.Units(f.T, f.Address(), f.reward); got != owed {
		f.Fatalf("WRONG farm: the farm holds %d reward units and owes %d", got, owed)
	}
	if got, want := n.Balance(f.T, f.Address()), f.base+uint64(len(f.members))*memberBalance; got != want {
		f.Fatalf("WRONG farm: the farm has %d microAlgos, want %d with %d members", got, want, len(f.members))
	}
}

// TestRewardsFarm runs the example with real transfers. After every step the farm
// holds exactly what it owes, and after the last member has left it can be deleted
// and has nothing.
func TestRewardsFarm(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		for _, same := range []bool{false, true} {
			f := openField(t, n, version, same)
			var users []crypto.Account
			for range 3 {
				u := n.Account(t, 10_000_000)
				f.fund(f.from, u, 1_000_000)
				users = append(users, u)
			}
			r := rand.New(rand.NewPCG(uint64(version), 4))
			for range 60 {
				u := users[r.IntN(3)]
				who := u.Address
				if r.IntN(2) == 0 {
					n.Until(t, n.Now(t)+r.Uint64N(50))
				}
				now := n.Now(t)
				m := f.members[who]
				switch r.IntN(6) {
				case 0, 1:
					deposit, amount := uint64(memberBalance), 1+r.Uint64N(300_000)
					if m != nil {
						deposit = 0
					}
					if amount > n.Units(t, who, f.staked) {
						continue
					}
					_, err := f.Send(f.stakeCall(u, deposit, amount))
					f.wants(nil, refusal(t, err), nil, "")
					_ = f.add(now, who, amount)
				case 2, 3:
					amount := r.Uint64N(300_000)
					if m != nil && (m.shares < amount || r.IntN(3) == 0) {
						amount = m.shares
					}
					got, text := f.as(u, "unstake", amount)
					reason := ""
					if err := f.remove(now, who, amount); err != nil {
						reason = err.Error()
					}
					f.wants(got, text, nil, reason)
				case 4:
					got, text := f.as(u, "claim")
					f.wants(got, text, f.take(now, who), "")
				case 5:
					amount, seconds := r.Uint64N(100_000), 1+r.Uint64N(100)
					got, text := f.as(f.from, "fund", n.Transfer(t, f.from, f.Address(), f.reward, amount), seconds)
					f.wants(got, text, nil, "")
					_ = f.stream(now, amount, seconds)
				}
				f.solvent()
			}

			// The end, in the order that a farm can expect.
			got, text := f.as(f.from, "stop")
			f.wants(got, text, f.stop(n.Now(t)), "")
			for _, u := range users {
				if m := f.members[u.Address]; m != nil {
					if m.shares > 0 {
						_, text := f.as(u, "unstake", m.shares)
						f.wants(nil, text, nil, "")
						_ = f.remove(n.Now(t), u.Address, m.shares)
					}
					got, text := f.as(u, "claim")
					f.wants(got, text, f.take(n.Now(t), u.Address), "")
				}
				f.solvent()
			}
			// Fractions of those who left can be a unit. The owner gets it in both ways.
			before, rest := n.Units(t, f.from.Address, f.reward), f.waiting()
			if same {
				got, text = f.as(f.from, "stop")
				f.wants(got, text, f.stop(n.Now(t)), "")
				f.solvent()
			}
			p := f.request(f.from, "")
			p.OnComplete = types.DeleteApplicationOC
			if _, err := f.Send(p); err != nil {
				t.Fatal("WRONG farm: ", err)
			}
			if got := n.Units(t, f.from.Address, f.reward) - before; got != rest {
				t.Fatalf("WRONG farm: %d units came back, want %d", got, rest)
			}
			if a := must[uint64](t)(f.left()); a != 0 {
				t.Fatalf("WRONG farm: %d microAlgos or assets are left", a)
			}
		}
	})
}

func (f *field) left() (uint64, error) {
	a, err := f.Node().Algod.AccountInformation(f.Address().String()).Do(context.Background())
	return a.Amount + uint64(len(a.Assets)), err
}

// TestRewardsFarmRefuses has the calls that must fail, and shows that a reward
// that cannot be sent does not hold back the stake.
func TestRewardsFarmRefuses(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		f := openField(t, n, version, false)
		u, other := n.Account(t, 10_000_000), n.Account(t, 10_000_000)
		f.fund(f.from, u, 1000)
		f.fund(f.from, other, 1000)
		gives := func(from crypto.Account, id, amount uint64) transaction.TransactionWithSigner {
			return n.Transfer(t, from, f.Address(), id, amount)
		}
		pays := func(from crypto.Account, to types.Address, amount uint64) transaction.TransactionWithSigner {
			return n.Payment(t, from, to, amount)
		}
		refused := func(want string, from crypto.Account, method string, args ...any) {
			t.Helper()
			got, text := f.as(from, method, args...)
			f.wants(got, text, nil, want)
		}
		const box = uint64(memberBalance)
		refused("the pool exists", f.from, "setup")
		refused("only the owner", u, "setup")
		refused("only the owner", u, "fund", gives(u, f.reward, 1), 10)
		refused("only the owner", u, "stop")
		refused("wrong asset", f.from, "fund", gives(f.from, f.staked, 1), 10)
		refused("wrong sender", f.from, "fund", gives(u, f.reward, 1), 10)
		refused("wrong receiver", f.from, "fund", n.Transfer(t, f.from, u.Address, f.reward, 1), 10)
		refused("wrong deposit", u, "stake", pays(u, f.Address(), 0), gives(u, f.staked, 5))
		refused("wrong deposit", u, "stake", pays(u, f.Address(), box-1), gives(u, f.staked, 5))
		refused("wrong receiver", u, "stake", pays(u, u.Address, box), gives(u, f.staked, 5))
		refused("wrong sender", u, "stake", pays(u, f.Address(), box), gives(other, f.staked, 5))
		refused("wrong asset", u, "stake", pays(u, f.Address(), box), gives(u, f.reward, 5))
		refused("nothing staked", u, "stake", pays(u, f.Address(), box), gives(u, f.staked, 0))
		refused("more shares than the member has", u, "unstake", 1)

		if _, err := f.Send(f.stakeCall(u, box, 100)); err != nil {
			t.Fatal("WRONG farm: ", err)
		}
		if _, text := f.as(f.from, "fund", gives(f.from, f.reward, 500), 10); text != "" {
			t.Fatal("WRONG farm: ", text)
		}
		n.Until(t, n.Now(t)+10)
		refused("wrong deposit", u, "stake", pays(u, f.Address(), box), gives(u, f.staked, 5))
		refused("more shares than the member has", u, "unstake", 101)
		refused("more shares than the member has", other, "unstake", 100)
		p := f.request(f.from, "")
		p.OnComplete = types.DeleteApplicationOC
		if _, err := f.Send(p); refusal(t, err) != "the pool has members or owes rewards" {
			t.Fatal("WRONG farm: ", err)
		}
		p = f.request(u, "")
		p.OnComplete = types.DeleteApplicationOC
		if _, err := f.Send(p); refusal(t, err) != "only the owner" {
			t.Fatal("WRONG farm: ", err)
		}

		// The member leaves the reward asset. The stake comes back all the same.
		sp := must[types.SuggestedParams](t)(n.Algod.SuggestedParams().Do(context.Background()))
		out, err := transaction.MakeAssetTransferTxn(u.Address.String(), f.from.Address.String(), 0, nil, sp, f.from.Address.String(), f.reward)
		if err != nil {
			t.Fatal(err)
		}
		n.Execute(t, transaction.TransactionWithSigner{Txn: out, Signer: transaction.BasicAccountTransactionSigner{Account: u}})
		if _, err := f.Send(f.request(u, "claim")); err == nil {
			t.Fatal("WRONG farm: a claim without the asset")
		}
		got, text := f.as(u, "unstake", 100)
		f.wants(got, text, nil, "")
		if n.Units(t, u.Address, f.staked) != 1000 {
			t.Fatal("WRONG farm: the stake is not back")
		}
		n.Execute(t, n.Transfer(t, u, u.Address, f.reward, 0))
		got, text = f.as(u, "claim")
		if text != "" || got.(uint64) < 499 {
			t.Fatal("WRONG farm: ", got, text)
		}
	})
}
