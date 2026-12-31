package test

import (
	"math/big"
	"math/rand/v2"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
)

func bucketBox(key string) []byte {
	return append([]byte("ratelimit_b"), append([]byte{byte(len(key) >> 8), byte(len(key))}, key...)...)
}

// bucket is what one key of package ratelimit should do, with big numbers in
// place of words. A part is 1/2^64 of a unit.
type bucket struct {
	capacity, seconds uint64
	used              *big.Int // parts
	exact             *big.Rat // the same without any rounding
	last              uint64
	known             bool
	past              []passed
}

type passed struct{ at, amount uint64 }

// at is the bucket at a later time. Only a use stores it, so looking at it does
// not round once more.
func (b *bucket) at(now uint64) *bucket {
	next := *b
	flow := new(big.Int).Mul(number(b.capacity), number(now-b.last))
	next.exact = new(big.Rat).Sub(b.exact, new(big.Rat).SetFrac(flow, number(b.seconds)))
	if next.exact.Sign() < 0 {
		next.exact.SetInt64(0)
	}
	next.used = new(big.Int).Sub(b.used, new(big.Int).Div(parts(flow), number(b.seconds)))
	if now-b.last >= b.seconds { // all is free, also if the limit was higher before
		next.used.SetInt64(0)
		next.exact.SetInt64(0)
	}
	if next.used.Sign() < 0 {
		next.used.SetInt64(0)
	}
	next.last = now
	return &next
}

func (b *bucket) left(now uint64) uint64 {
	left := new(big.Int).Sub(parts(number(b.capacity)), b.at(now).used)
	if left.Sign() < 0 {
		return 0
	}
	return left.Rsh(left, 64).Uint64()
}

func (b *bucket) use(now, amount uint64) bool {
	if amount > b.left(now) {
		return false
	}
	*b = *b.at(now)
	b.used.Add(b.used, parts(number(amount)))
	b.exact.Add(b.exact, new(big.Rat).SetInt(number(amount)))
	b.past = append(b.past, passed{now, amount})
	b.known = true
	return true
}

// held tells whether in every time between two uses no more passed than the
// capacity and what flowed off in that time.
func (b *bucket) held() bool {
	for i, first := range b.past {
		sum := new(big.Int)
		for _, p := range b.past[i:] {
			sum.Add(sum, number(p.amount))
			most := new(big.Int).Mul(number(b.capacity), new(big.Int).Add(number(b.seconds), number(p.at-first.at)))
			if new(big.Int).Mul(sum, number(b.seconds)).Cmp(most) > 0 {
				return false
			}
		}
	}
	return true
}

// close tells whether the rounding holds back less than one unit.
func (b *bucket) close() bool {
	most := new(big.Rat).Add(b.exact, big.NewRat(1, 1))
	used := new(big.Rat).SetFrac(b.used, parts(big.NewInt(1)))
	return used.Cmp(b.exact) >= 0 && used.Cmp(most) < 0
}

// TestRatelimit compares random uses of several limits with the model: small ones,
// and capacities and times near 2^64.
func TestRatelimit(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "ratelimit/testdata/library.go", 10_000_000)
		r := rand.New(rand.NewPCG(uint64(version), 5))
		all := map[string]*bucket{}
		limits := []struct {
			key               string
			capacity, seconds uint64
		}{{"", 1000, 100}, {"a", 7, 3}, {"b", 10, 1000}, {"ab", full, 1}, {"none", 0, 5}, {"both", full, full}, {string(make([]byte, 51)), full - 1, 86_400}, {"slow", 1, full}}
		for _, l := range limits {
			all[l.key] = &bucket{capacity: l.capacity, seconds: l.seconds, used: new(big.Int), exact: new(big.Rat)}
		}
		for range 200 {
			l := limits[r.IntN(len(limits))]
			b := all[l.key]
			if r.IntN(2) == 0 {
				n.Until(t, n.Now(t)+[]uint64{1, 2, r.Uint64N(20), l.seconds % 1_000_000, r.Uint64N(5000)}[r.IntN(5)])
			}
			now := n.Now(t)
			left := b.left(now)
			if !b.at(now).close() {
				t.Fatal("the model is not close to the exact numbers")
			}
			boxes := [][]byte{bucketBox(l.key)}
			call := func(want string, method string, args ...any) any {
				t.Helper()
				got, text := a.call(t, boxes, method, append([]any{[]byte(l.key)}, args...)...)
				if text != want {
					t.Fatalf("WRONG ratelimit.%s: refused with %q, want %q, with %d left of %d in %d", method, text, want, left, l.capacity, l.seconds)
				}
				return got
			}
			switch r.IntN(8) {
			case 0:
				want := ""
				if left != l.capacity {
					want = "a part of the limit is used"
				}
				if call(want, "drop", l.capacity, l.seconds); want == "" {
					b.known = false
				}
			case 1:
				if r.IntN(3) == 0 {
					call("", "reset")
					b.used, b.exact, b.known, b.past = new(big.Int), new(big.Rat), false, nil
				}
			default:
				amount := []uint64{left, left, left / 2, r.Uint64() % (left/3 + 1), 1, 0}[r.IntN(6)]
				if left < full && r.IntN(4) == 0 {
					amount = left + 1
				}
				want := "over the limit"
				if b.use(now, amount) {
					want = ""
				}
				call(want, "use", amount, l.capacity, l.seconds)
				if !b.held() {
					t.Fatalf("WRONG ratelimit.Use: more than %d in %d seconds: %v", l.capacity, l.seconds, b.past)
				}
			}
			if got, want := call("", "left", l.capacity, l.seconds), b.left(now); got != want {
				t.Fatalf("WRONG ratelimit.Left: %v, want %d of %d in %d", got, want, l.capacity, l.seconds)
			}
			if stored := a.box(t, boxes[0]); (stored != nil) != b.known {
				t.Fatalf("WRONG ratelimit.Drop: box %x, want one: %t", stored, b.known)
			}
		}

		// The edge that a window with a fixed begin has: nearly twice the limit in a
		// moment. Here it is the limit once, and then only what flows off.
		key := []byte("edge")
		boxes := [][]byte{bucketBox("edge")}
		use := func(want string, amount, capacity, seconds uint64) {
			t.Helper()
			if _, text := a.call(t, boxes, "use", key, amount, capacity, seconds); text != want {
				t.Fatalf("WRONG ratelimit.Use: %q, want %q for %d", text, want, amount)
			}
		}
		left := func(want, capacity, seconds uint64) {
			t.Helper()
			if got, _ := a.call(t, boxes, "left", key, capacity, seconds); got != want {
				t.Fatalf("WRONG ratelimit.Left: %v, want %d", got, want)
			}
		}
		use("", 1000, 1000, 100)
		n.Until(t, n.Now(t)+1)
		use("over the limit", 11, 1000, 100)
		use("", 10, 1000, 100)
		n.Until(t, n.Now(t)+99)
		left(990, 1000, 100)
		n.Until(t, n.Now(t)+1)
		left(1000, 1000, 100)
		// Another limit for the same key: what is used stays used.
		use("", 800, 1000, 100)
		left(0, 500, 100)
		use("over the limit", 1, 500, 100)
		left(1200, 2000, 100)
		n.Until(t, n.Now(t)+80)
		left(100, 500, 100)
		n.Until(t, n.Now(t)+19)
		left(195, 500, 100)
		n.Until(t, n.Now(t)+1) // the whole time without a use
		left(500, 500, 100)
		// A capacity of 0 for a while. Then nothing is left, but 400 are still used, and
		// nobody can make them free by deleting the box.
		use("", 400, 500, 100)
		for _, capacity := range []uint64{0, 1, 500} {
			if _, text := a.call(t, boxes, "drop", key, capacity, 100); text != "a part of the limit is used" {
				t.Fatalf("WRONG ratelimit.Drop: %q with a capacity of %d", text, capacity)
			}
		}
		left(100, 500, 100)
		n.Until(t, n.Now(t)+100)
		for _, method := range []string{"left", "drop"} {
			if _, text := a.call(t, boxes, method, key, 5, 0); text != "the limit needs a time" {
				t.Fatalf("WRONG ratelimit.%s: %q without a time", method, text)
			}
		}
		use("the limit needs a time", 1, 5, 0)
		balance, _ := a.call(t, nil, "bucketBalance")
		if want := 2500 + 400*uint64(len(boxes[0])+len(a.box(t, boxes[0]))); balance.(uint64)+400*4 != want {
			t.Errorf("WRONG ratelimit.Use: %v for the box without its key, want %d", balance, want-1600)
		}
	})
}

// TestRatelimitBank runs the example: a thief with all of the balances still gets
// only the limit, and users get everything in the end.
func TestRatelimitBank(t *testing.T) {
	const day, daily = 86_400, 1000
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		owner := n.Account(t, 10_000_000)
		id := n.Asset(t, owner, 1_000_000)
		a := create(t, n, version, "ratelimit/testdata/bank.go", 200_000+2500+400*(13+3+24), id, daily)
		as := func(want string, from crypto.Account, method string, args ...any) any {
			t.Helper()
			a.from = from
			p := a.params(t, [][]byte{bucketBox("out"), append([]byte("b"), from.Address[:]...)}, method, args...)
			p.ForeignAssets = []uint64{id}
			p.SuggestedParams.Fee = 2000
			r, err := a.Send(p)
			if text := refusal(t, err); text != want {
				t.Fatalf("WRONG bank: %s is refused with %q, want %q", method, text, want)
			}
			return r.ReturnValue
		}
		boss := a.from
		var users []crypto.Account
		as("only the owner", owner, "setup")
		as("", boss, "setup")
		for range 2 {
			u := n.Account(t, 5_000_000)
			n.Execute(t, n.Transfer(t, u, u.Address, id, 0))
			n.Execute(t, n.Transfer(t, owner, u.Address, id, 5000))
			as("trap at balances[txn.Sender]", u, "deposit", n.Transfer(t, u, a.Address(), id, 1))
			as("wrong amount", u, "open", n.Payment(t, u, a.Address(), 18_899))
			as("", u, "open", n.Payment(t, u, a.Address(), 18_900))
			as("has an account", u, "open", n.Payment(t, u, a.Address(), 18_900))
			as("wrong asset", u, "deposit", n.Transfer(t, u, a.Address(), n.Asset(t, u, 5), 0))
			if got := as("", u, "deposit", n.Transfer(t, u, a.Address(), id, 3000)); got != uint64(3000) {
				t.Fatalf("WRONG bank: %v", got)
			}
			users = append(users, u)
		}
		x, y := users[0], users[1]
		as("over the limit", x, "withdraw", daily+1)
		as("more than there is", x, "withdraw", 3001)
		as("", x, "withdraw", 700)
		as("over the limit", y, "withdraw", 301)
		as("", y, "withdraw", 300)
		as("over the limit", y, "withdraw", 1)
		n.Until(t, n.Now(t)+day/2)
		if got := as("", y, "left"); got != uint64(500) {
			t.Fatalf("WRONG bank: %v left, want 500", got)
		}
		as("over the limit", y, "withdraw", 501)
		as("trap at holders.Exists(holder{Role: role, Account: who})", x, "setPaused", true)
		as("", boss, "setPaused", true)
		as("the application is paused", x, "withdraw", 1)
		as("", boss, "setPaused", false)
		out := uint64(1000)
		for range 10 { // nobody is stuck: a limit each day
			n.Until(t, n.Now(t)+day)
			for _, u := range users {
				left := as("", u, "left").(uint64)
				has := word(a.box(t, append([]byte("b"), u.Address[:]...)))
				as("", u, "withdraw", min(left, has))
				out += min(left, has)
			}
		}
		if out != 6000 || n.Units(t, x.Address, id) != 5000 || n.Units(t, y.Address, id) != 5000 || n.Units(t, a.Address(), id) != 0 {
			t.Fatalf("WRONG bank: %d came out", out)
		}
	})
}

func word(b []byte) uint64 { return new(big.Int).SetBytes(b).Uint64() }

func TestRatelimitCost(t *testing.T) {
	table := costs{}
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "ratelimit/testdata/library.go", 1_000_000)
		table.add(version, "Bytes of the test contract with all functions", uint64(len(a.Files["approval.bin"])))
		run := func(name, method string, args ...any) {
			t.Helper()
			boxes := [][]byte{bucketBox("key")}
			table.add(version, name, a.units(t, a.params(t, boxes, method, args...)))
			if _, text := a.call(t, boxes, method, args...); text != "" {
				t.Fatal(text)
			}
			n.Until(t, n.Now(t)+7)
		}
		key := []byte("key")
		run("`Use`, first one", "use", key, 100, 1000, 60)
		run("`Use`", "use", key, 100, 1000, 61)
		run("`Left`", "left", key, 1000, 61)
		n.Until(t, n.Now(t)+61)
		run("`Drop`", "drop", key, 1000, 61)
		run("`Reset`", "reset", key)
	})
	table.check(t, "ratelimit/README.md")
}
