package ledger

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/client/v2/common/models"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
	"tealgo.dev/x/exp"
)

const shareUnit = 100000

// Sign the exact group with its real accounts and fee, then submit it.
func shareCall(a application, p transaction.AddMethodCallParams, inner int, accounts ...types.Address) any {
	t := a.t
	t.Helper()
	p = withAccounts(p, accounts)
	name := p.Method.Name
	var g transaction.AtomicTransactionComposer
	if err := tealtest.Add(&g, p); err != nil {
		t.Fatal(err)
	}
	r := must[transaction.SimulateResult](t)(g.Simulate(t.Context(), a.Node.Algod, models.SimulateRequest{})).SimulateResponse.TxnGroups[0]
	if r.FailureMessage != "" {
		a.wrong(name, "refused: %.300v", a.Node.Explain(errors.New(r.FailureMessage)))
	}
	if r.AppBudgetAdded != 700 || r.AppBudgetConsumed == 0 || r.AppBudgetConsumed > 700 {
		t.Fatalf("%s %d/%d", name, r.AppBudgetConsumed, r.AppBudgetAdded)
	}
	result := must[transaction.ABIMethodResult](t)(a.Send(p))
	if got := len(result.TransactionInfo.InnerTxns); got != inner {
		a.wrong(name, "%d inner payments, want %d", got, inner)
	}
	a.log("%s %d/700 fee=%d inner=%d", name, r.AppBudgetConsumed, p.SuggestedParams.Fee, inner)
	return result.ReturnValue
}

// shareRefuse wants a refusal on the ledger, not in the local ABI encoder, with
// the text of a check. The text is empty for an instruction.
func shareRefuse(why string, a application, p transaction.AddMethodCallParams, accounts ...types.Address) {
	a.t.Helper()
	a.refused(why, withAccounts(p, accounts))
}

// shareCrowd sends the two transactions of a call with a third one in their group.
func shareCrowd(a application, p transaction.AddMethodCallParams, third transaction.TransactionWithSigner) {
	a.t.Helper()
	var g transaction.AtomicTransactionComposer
	err := tealtest.Add(&g, p)
	if err == nil {
		err = g.AddTransaction(third)
	}
	if err != nil {
		a.t.Fatal(err)
	}
	_, err = g.Execute(a.Node.Algod, a.t.Context(), 4)
	a.judge("payment group", p, err)
}

func withAccounts(p transaction.AddMethodCallParams, accounts []types.Address) transaction.AddMethodCallParams {
	for _, addr := range accounts {
		p.ForeignAccounts = append(p.ForeignAccounts, addr.String())
	}
	return p
}

func TestFairShare(t *testing.T) {
	n := tealtest.StartAVM(t, 14)
	owner := n.Account(t, 500_000_000)
	caller := n.Account(t, 100_000_000)
	var payers [3]crypto.Account
	var donors, projects [3][32]byte
	var recipients [3]types.Address
	for i := range 3 {
		payers[i] = n.Account(t, 100_000_000)
		donors[i] = payers[i].Address
		recipients[i] = n.Account(t, 1_000_000).Address
		projects[i] = recipients[i]
	}
	sp := must[types.SuggestedParams](t)(n.Algod.SuggestedParams().Do(t.Context()))
	genesis := [32]byte(sp.GenesisHash)
	c := build(t, "fairshare")
	base := exp.FairSharePlan{Contributions: [3]uint64{3, 2, 1}, Spending: [3]uint64{2, 1, 3}, Values: [3][3]uint64{{0, 0, 10}, {2, 0, 0}, {0, 1, 0}}}
	open := func(a application, p exp.FairSharePlan, cutoff uint64) transaction.AddMethodCallParams {
		data, ok := p.Encode()
		if !ok {
			t.Fatal("invalid fixture")
		}
		seed := n.Payment(t, a.sender, a.Address(), shareUnit)
		return a.params(1000, "open", seed, donors[0], donors[1], donors[2], projects[0], projects[1], projects[2], data, cutoff, cutoff+10)
	}
	campaign := func(t *testing.T, p exp.FairSharePlan, rounds uint64) (application, []byte) {
		a := newApplication(t, n, c, owner)
		cutoff := n.Round(t) + rounds
		want, ok := p.Snapshot(genesis, a.ID, cutoff, cutoff+10, donors, projects)
		got := octets(t, shareCall(a, open(a, p, cutoff), 0))
		if !ok || !bytes.Equal(got, want[:]) || !bytes.Equal(a.Global(t, "digest").([]byte), want[:]) {
			a.wrong("open", "commitment %x want %x", got, want)
		}
		a.sender = caller
		return a, want[:]
	}
	pledge := func(a application, i int, key []byte) transaction.AddMethodCallParams {
		a.sender = payers[i]
		return a.params(1000, "pledge", n.Payment(t, payers[i], a.Address(), base.Contributions[i]*shareUnit), i, key)
	}
	fund := func(a application, key []byte) {
		for i := range 3 {
			if got := shareCall(a, pledge(a, i, key), 0); got != uint64(1<<(i+1)-1) {
				a.wrong("pledge", "funded %v", got)
			}
		}
	}
	// balance compares what an account has after a call of the method.
	balance := func(a application, method string, addr types.Address, want uint64) {
		a.t.Helper()
		if got := n.Balance(a.t, addr); got != want {
			a.wrong(method, "%s has %d, want %d", addr, got, want)
		}
	}
	// The caller names its own address, so that only the contract can refuse.
	rekeyed := func(a application, p transaction.AddMethodCallParams, accounts ...types.Address) {
		a.t.Helper()
		p.RekeyTo = a.sender.Address
		shareRefuse("rekey", a, p, accounts...)
	}
	// A broken contract can let a donor close the account. Later parts need it.
	refill := func() {
		if n.Balance(t, payers[0].Address) == 0 {
			n.Pay(t, payers[0].Address, 100*shareUnit)
		}
	}
	retire := func(a application) {
		a.t.Helper()
		rekeyed(a, a.params(2000, "retire"), owner.Address)
		prev := n.Balance(a.t, owner.Address)
		shareCall(a, a.params(2000, "retire"), 1, owner.Address)
		balance(a, "retire", owner.Address, prev+shareUnit)
		balance(a, "retire", a.Address(), 0)
		shareRefuse("empty", a, a.params(2000, "retire"), owner.Address)
	}
	destroy := func(a application, who crypto.Account, fee uint64) transaction.AddMethodCallParams {
		a.sender = who
		p := a.params(fee, "destroy")
		p.OnComplete = types.DeleteApplicationOC
		return p
	}
	t.Run("guards", func(t *testing.T) {
		a := application{&tealtest.App{Contract: c, Node: n}, t, owner, nil}
		bad := a.params(1000, "create")
		bad.RekeyTo = owner.Address
		shareRefuse("rekey", a, bad)
		shareCall(a, a.params(1000, "create"), 0)
		plan, _ := base.Encode()
		bad = a.params(1000, "check", plan)
		bad.RekeyTo = owner.Address
		shareRefuse("rekey", a, bad)
		bad = destroy(a, owner, 1000)
		bad.RekeyTo = owner.Address
		shareRefuse("rekey", a, bad)
		shareRefuse("creator", a, destroy(a, caller, 1000))
		shareRefuse("no method takes this call: its name and types, the number of arguments, or an action such as OptIn or DeleteApplication does not fit", a, a.params(1000, "destroy"))
		shareCall(a, destroy(a, owner, 1000), 0)
	})
	t.Run("never opened surplus", func(t *testing.T) {
		a := newApplication(t, n, c, owner)
		n.Pay(t, a.Address(), shareUnit)
		before := n.Balance(t, owner.Address)
		shareCall(a, destroy(a, owner, 2000), 1)
		balance(a, "destroy", owner.Address, before+shareUnit-2000)
		balance(a, "destroy", a.Address(), 0)
	})
	t.Run("settlement", func(t *testing.T) {
		terms := base
		terms.Spending = [3]uint64{}
		solved, err := terms.Solve()
		if err != nil || solved != base {
			t.Fatalf("preflight got %+v, %v, want %+v", solved, err, base)
		}
		a, key := campaign(t, solved, 16)
		shareRefuse("unavailable", a, a.params(4000, "settle", key), recipients[:]...)
		fund(a, key)
		shareRefuse("retire first", a, destroy(a, owner, 2000))
		balance(a, "destroy", a.Address(), 7*shareUnit)
		shareRefuse("unavailable", a, a.params(4000, "settle", make([]byte, 32)), recipients[:]...)
		rekeyed(a, a.params(4000, "settle", key), recipients[:]...)
		shareRefuse("outstanding", a, a.params(2000, "retire"), owner.Address)
		shareRefuse("unavailable", a, a.params(2000, "refund", 0), payers[0].Address)
		// Failure on the final inner payment must roll back earlier payments.
		shareRefuse("", a, a.params(4000, "settle", key), recipients[:2]...)
		balance(a, "settle", a.Address(), 7*shareUnit)
		a.has("settle", "settled", uint64(0))
		shareCall(a, a.params(4000, "settle", key), 3, recipients[:]...)
		for i, who := range recipients {
			balance(a, "settle", who, 1_000_000+base.Spending[i]*shareUnit)
		}
		balance(a, "settle", a.Address(), shareUnit)
		shareRefuse("unavailable", a, a.params(4000, "settle", key), recipients[:]...)
		shareRefuse("retire first", a, destroy(a, owner, 2000))
		retire(a)
		for n.Round(t)+1 < a.Global(t, "end").(uint64) {
			n.Pay(t, caller.Address, 1)
		}
		shareRefuse("unavailable", a, a.params(2000, "refund", 0), payers[0].Address)
	})
	t.Run("scores", func(t *testing.T) {
		a := newApplication(t, n, c, owner)
		// Test all partitions of the six units with positive utilities.
		for x := uint64(1); x < 5; x++ {
			for y := uint64(1); y < 6-x; y++ {
				p := base
				p.Spending = [3]uint64{x, y, 6 - x - y}
				plan, _ := p.Encode()
				a.want(p.Fair(), 1000, "check", plan)
			}
		}
		// All nine values matter. At equal spending the three utilities
		// differ (12, 24, 36) but each project score is exactly one.
		mixed := exp.FairSharePlan{
			Contributions: [3]uint64{2, 2, 2},
			Spending:      [3]uint64{2, 2, 2},
			Values:        [3][3]uint64{{3, 2, 1}, {2, 6, 4}, {6, 3, 9}},
		}
		for _, want := range []bool{true, false} {
			plan, ok := mixed.Encode()
			if !ok || mixed.Fair() != want {
				t.Fatal(mixed)
			}
			a.want(want, 1000, "check", plan)
			mixed.Values[2][2] = 10
		}
		near := exp.FairSharePlan{Contributions: [3]uint64{1, 1, 9998}, Spending: [3]uint64{10000, 0, 0}, Values: [3][3]uint64{{9, 10, 9}, {10, 9, 10}, {1, 1, 1}}}
		data, _ := near.Encode()
		a.want(false, 1000, "check", data) // a near miss, that rounding would accept
		shareRefuse("unfair", a, open(a, near, n.Round(t)+40))
		for i := range 3 {
			near.Values[i] = [3]uint64{10, 10, 10}
		}
		data, _ = near.Encode()
		a.want(true, 1000, "check", data) // the largest products
		a.reject(1000, "check", data[:119])
		a.reject(1000, "check", append(data, 0))
		for i := 0; i < 120; i += 8 {
			bad := bytes.Clone(data)
			bad[i] = 255
			a.reject(1000, "check", bad)
		}
		data[55] = 0
		a.reject(1000, "check", data)
	})
	t.Run("authentication", func(t *testing.T) {
		defer refill()
		a := newApplication(t, n, c, owner)
		cutoff := n.Round(t) + 60
		stranger := a
		stranger.sender = caller
		shareRefuse("opening", a, open(stranger, base, cutoff))
		// Five rounds remain for the pledges. A refused call makes no round.
		shareRefuse("opening", a, open(a, base, n.Round(t)+1+4))
		short := newApplication(t, n, c, owner)
		brief := open(short, base, n.Round(t)+1+5)
		brief.MethodArgs[9] = n.Round(t) + 1 + 1_000_000
		shareCall(short, brief, 0)
		far := open(a, base, cutoff)
		far.MethodArgs[9] = n.Round(t) + 1 + 1_000_001
		shareRefuse("opening", a, far)
		for _, v := range []struct {
			deadline uint64
			why      string
		}{{0, "settlement window"}, {cutoff - 1, "settlement window"}, {cutoff, "settlement window"}, {cutoff + 9, "settlement window"}, {^uint64(0), "opening"}} {
			bad := open(a, base, cutoff)
			bad.MethodArgs[9] = v.deadline
			shareRefuse(v.why, a, bad)
		}
		// Arguments 1 to 3 are the donors, 4 to 6 the projects.
		for i := 1; i <= 6; i++ {
			own, others := donors, projects
			if i > 3 {
				own, others = projects, donors
			}
			for _, v := range []struct {
				who any
				why string
			}{{[32]byte{}, "address"}, {a.Address(), "address"}, {own[i%3], "duplicate"}, {others[0], "overlap"}, {others[1], "overlap"}, {others[2], "overlap"}} {
				p := open(a, base, cutoff)
				p.MethodArgs[i] = v.who
				shareRefuse(v.why, a, p)
			}
		}
		// The reserve comes from the creator, to the application, in full, with
		// nothing else in the group. An account that has a balance already takes a
		// payment below the minimum, so that the contract has to refuse it.
		rich := newApplication(t, n, c, owner)
		n.Pay(t, rich.Address(), shareUnit)
		p := open(rich, base, cutoff)
		p.RekeyTo = owner.Address
		shareRefuse("rekey", rich, p)
		shareRefuse("unavailable", rich, rich.params(2000, "refund", 0), payers[0].Address)
		shareRefuse("outstanding", rich, rich.params(2000, "retire"), owner.Address)
		for _, v := range []struct {
			why    string
			change func(*transaction.TransactionWithSigner)
		}{
			{"reserve sender", func(p *transaction.TransactionWithSigner) { *p = n.Payment(t, caller, rich.Address(), shareUnit) }},
			{"payment", func(p *transaction.TransactionWithSigner) { p.Txn.Receiver = owner.Address }},
			{"payment", func(p *transaction.TransactionWithSigner) { p.Txn.Amount++ }},
			{"payment", func(p *transaction.TransactionWithSigner) { p.Txn.Amount-- }},
			{"unsafe payment", func(p *transaction.TransactionWithSigner) { p.Txn.RekeyTo = owner.Address }},
		} {
			p := open(rich, base, cutoff)
			seed := p.MethodArgs[0].(transaction.TransactionWithSigner)
			v.change(&seed)
			p.MethodArgs[0] = seed
			shareRefuse(v.why, rich, p)
		}
		// The ledger already keeps the creator of an application from closing its account.
		shareCrowd(rich, open(rich, base, cutoff), n.Payment(t, caller, caller.Address, 0))
		rich.has("open", "end", uint64(0))
		a.has("open", "end", uint64(0))
		key := octets(t, shareCall(a, open(a, base, cutoff), 0))
		shareRefuse("opening", a, open(a, base, cutoff+1))
		// The same economics under another application ID cannot be replayed.
		other := newApplication(t, n, c, owner)
		shareCall(other, open(other, base, cutoff), 0)
		shareRefuse("campaign", other, pledge(other, 0, key))
		before := n.Balance(t, payers[0].Address)
		shareRefuse("campaign", a, pledge(a, 0, make([]byte, 32)))
		p = pledge(a, 0, key)
		p.MethodArgs[1] = 1
		shareRefuse("donor", a, p)
		p = pledge(a, 0, key)
		p.RekeyTo = payers[0].Address
		shareRefuse("rekey", a, p)
		for i, why := range []string{"payment", "payment", "payment", "unsafe payment", "unsafe payment", "direct donor"} {
			p = pledge(a, 0, key)
			pay := p.MethodArgs[0].(transaction.TransactionWithSigner)
			switch i {
			case 0:
				pay.Txn.Amount--
			case 1:
				pay.Txn.Amount++
			case 2:
				pay.Txn.Receiver = caller.Address
			case 3:
				// Rekey to self keeps the second signature valid so AVM sees it.
				pay.Txn.RekeyTo = payers[0].Address
			case 4:
				pay.Txn.CloseRemainderTo = caller.Address
				// Pool both fees before the attempted close.
				pay.Txn.Fee = 2000
				p.SuggestedParams.Fee = 0
			case 5:
				pay = n.Payment(t, caller, a.Address(), 3*shareUnit)
			}
			p.MethodArgs[0] = pay
			shareRefuse(why, a, p)
		}
		shareCrowd(a, pledge(a, 0, key), n.Payment(t, caller, caller.Address, 0))
		balance(a, "pledge", payers[0].Address, before)
		balance(a, "pledge", a.Address(), shareUnit)
		shareCall(a, pledge(a, 0, key), 0)
		shareRefuse("donor", a, pledge(a, 0, key))
		balance(a, "pledge", a.Address(), 4*shareUnit)
	})
	t.Run("relay guards", func(t *testing.T) {
		defer refill()
		a, key := campaign(t, base, 24)
		relay := func(i int, donor crypto.Account) transaction.AddMethodCallParams {
			pay := n.Payment(t, donor, a.Address(), base.Contributions[i]*shareUnit)
			pay.Txn.Fee = 2000
			return a.params(0, "pledgeFor", pay, i, key)
		}
		// Exercise the app independently of the SDK and the relay LogicSig.
		for i, why := range []string{"relay", "donor", "payment", "payment", "unsafe payment", "unsafe payment", "rekey", "relay", "campaign", "campaign", "relay", "payment"} {
			q := relay(0, payers[0])
			pay := q.MethodArgs[0].(transaction.TransactionWithSigner)
			switch i {
			case 0:
				pay = relay(0, caller).MethodArgs[0].(transaction.TransactionWithSigner)
			case 1:
				pay = relay(0, payers[1]).MethodArgs[0].(transaction.TransactionWithSigner)
			case 2:
				pay.Txn.Amount--
			case 3:
				pay.Txn.Receiver = caller.Address
			case 4:
				pay.Txn.RekeyTo = payers[0].Address
			case 5:
				pay.Txn.CloseRemainderTo = caller.Address
			case 6:
				q.RekeyTo = caller.Address
			case 7:
				q.SuggestedParams.Fee = 1000
			case 8:
				q.MethodArgs[2] = make([]byte, 32)
			case 9:
				q.MethodArgs[1] = 3
			case 10: // the donor calls
				q = a.params(0, "pledgeFor", pay, 0, key)
				q.Sender, q.Signer = payers[0].Address, transaction.BasicAccountTransactionSigner{Account: payers[0]}
			case 11:
				pay.Txn.Amount++
			}
			q.MethodArgs[0] = pay
			shareRefuse(why, a, q)
		}
		shareCrowd(a, relay(0, payers[0]), n.Payment(t, caller, caller.Address, 0))
		a.has("pledgeFor", "funded", uint64(0))
		balance(a, "open", a.Address(), shareUnit)
		shareCall(a, relay(0, payers[0]), 0)
		shareRefuse("donor", a, relay(0, payers[0]))
		shareRefuse("donor", a, pledge(a, 0, key))
		shareCall(a, pledge(a, 1, key), 0)
		shareRefuse("donor", a, relay(1, payers[1]))
		for n.Round(t)+1 < a.Global(t, "cutoff").(uint64) {
			n.Pay(t, caller.Address, 1)
		}
		shareRefuse("campaign", a, relay(2, payers[2]))
		a.has("pledgeFor", "funded", uint64(3))
	})
	t.Run("last rounds", func(t *testing.T) {
		a, key := campaign(t, base, 6)
		cutoff := a.Global(t, "cutoff").(uint64)
		shareCall(a, pledge(a, 2, key), 0)
		shareCall(a, pledge(a, 1, key), 0)
		for n.Round(t)+1 < cutoff-1 {
			n.Pay(t, caller.Address, 1)
		}
		shareCall(a, pledge(a, 0, key), 0)
		if n.Round(t) != cutoff-1 {
			t.Fatal("missed last pledge")
		}
		// The last round for the settlement is the one before the refunds.
		for n.Round(t)+1 < a.Global(t, "end").(uint64)-1 {
			n.Pay(t, caller.Address, 1)
		}
		shareCall(a, a.params(4000, "settle", key), 3, recipients[:]...)
		retire(a)
		shareCall(a, destroy(a, owner, 1000), 0)
	})
	for _, count := range []int{0, 1, 2, 3} {
		t.Run(fmt.Sprintf("refund_%d", count), func(t *testing.T) {
			a, key := campaign(t, base, 9)
			for i := range count {
				shareCall(a, pledge(a, i, key), 0)
			}
			cutoff := a.Global(t, "cutoff").(uint64)
			end := a.Global(t, "end").(uint64)
			for n.Round(t)+1 < cutoff {
				n.Pay(t, caller.Address, 1)
			}
			if end-cutoff != 10 {
				a.wrong("open", "settlement window of %d rounds", end-cutoff)
			}
			shareRefuse("campaign", a, pledge(a, 2, key))
			for n.Round(t)+1 < end-1 {
				n.Pay(t, caller.Address, 1)
			}
			shareRefuse("unavailable", a, a.params(2000, "refund", 0), payers[0].Address)
			shareRefuse("outstanding", a, a.params(2000, "retire"), owner.Address)
			n.Pay(t, caller.Address, 1)
			shareRefuse("unavailable", a, a.params(2000, "refund", 3), payers[0].Address)
			shareRefuse("unavailable", a, a.params(4000, "settle", key), recipients[:]...)
			shareRefuse("campaign", a, pledge(a, 2, key))
			if count > 0 {
				shareRefuse("outstanding", a, a.params(2000, "retire"), owner.Address)
			}
			if count < 3 {
				shareRefuse("unpaid", a, a.params(2000, "refund", 2), payers[2].Address)
			}
			for i := range count {
				shareRefuse("retire first", a, destroy(a, owner, 2000))
				who := payers[i].Address
				before := n.Balance(t, who)
				rekeyed(a, a.params(2000, "refund", i), who)
				shareCall(a, a.params(2000, "refund", i), 1, who)
				balance(a, "refund", who, before+base.Contributions[i]*shareUnit)
				shareRefuse("unpaid", a, a.params(2000, "refund", i), who)
			}
			balance(a, "refund", a.Address(), shareUnit)
			retire(a)
			shareRefuse("creator", a, destroy(a, caller, 2000))
			// Untracked transfers after close can be swept repeatedly while the app exists.
			for range 2 {
				n.Pay(t, a.Address(), shareUnit)
				retire(a)
			}
			n.Pay(t, a.Address(), shareUnit)
			before := n.Balance(t, owner.Address)
			shareCall(a, destroy(a, owner, 2000), 1)
			balance(a, "destroy", owner.Address, before+shareUnit-2000)
			balance(a, "destroy", a.Address(), 0)
		})
	}
	t.Run("two project settlement", func(t *testing.T) {
		p := base
		p.Values = [3][3]uint64{{1, 0, 0}, {0, 1, 0}, {0, 1, 0}}
		p.Spending = [3]uint64{3, 3, 0}
		a, key := campaign(t, p, 20)
		fund(a, key)
		before := n.Balance(t, recipients[2])
		shareCall(a, a.params(3000, "settle", key), 2, recipients[:2]...)
		balance(a, "settle", recipients[2], before)
		retire(a)
	})
	t.Run("alternative allocation", func(t *testing.T) {
		p := base
		p.Values = [3][3]uint64{{1, 1, 1}, {1, 1, 1}, {1, 1, 1}}
		p.Spending = [3]uint64{0, 6, 0}
		a, key := campaign(t, p, 20)
		p.Spending = [3]uint64{6, 0, 0}
		end := a.Global(t, "end").(uint64)
		other, ok := p.Snapshot(genesis, a.ID, end-10, end, donors, projects)
		if !ok || bytes.Equal(other[:], key) {
			t.Fatal("alternative allocation collision")
		}
		shareRefuse("campaign", a, pledge(a, 0, other[:]))
		fund(a, key)
		shareRefuse("unavailable", a, a.params(2000, "settle", other[:]), recipients[:]...)
		before := n.Balance(t, recipients[1])
		shareCall(a, a.params(2000, "settle", key), 1, recipients[1])
		balance(a, "settle", recipients[1], before+6*shareUnit)
		retire(a)
	})
}
