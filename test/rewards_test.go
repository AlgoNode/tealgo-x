package test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

const full = uint64(math.MaxUint64)

func poolBox(pool uint64) []byte { return binary.BigEndian.AppendUint64([]byte("rewards_p"), pool) }

func memberBox(pool uint64, who types.Address) []byte {
	return append(binary.BigEndian.AppendUint64([]byte("rewards_m"), pool), who[:]...)
}

func names(pool uint64, who types.Address) [][]byte {
	return [][]byte{poolBox(pool), memberBox(pool, who)}
}

// ledgerPool is one pool of the test contract next to its model.
type ledgerPool struct {
	boxed
	*testing.T
	*income
	pool uint64
	log  []string // what was done, for a complaint
}

func (l *ledgerPool) wrong(function, format string, args ...any) {
	l.Helper()
	l.Errorf("WRONG rewards.%s: %s\nafter %s", function, fmt.Sprintf(format, args...), l.log)
}

// do runs one action on the ledger and on the model and compares the answers.
func (l *ledgerPool) do(action string, who types.Address, a, b uint64) {
	l.Helper()
	now := l.Node.Now(l.T)
	boxes, args, method := names(l.pool, who), []any{l.pool}, action
	var want any
	var err error
	switch action {
	case "add":
		args, err = append(args, who, a), l.add(now, who, a)
	case "remove":
		args, err = append(args, who, a), l.remove(now, who, a)
	case "take":
		args, want = append(args, who), l.take(now, who)
	case "share":
		args, err = append(args, a), l.share(now, a)
	case "stream":
		args, err = append(args, a, b), l.stream(now, a, b)
	case "stop":
		want = l.stop(now)
	case "end":
		if amount, refused := l.end(); refused == nil {
			want = amount
		} else {
			err = refused
		}
	}
	l.log = append(l.log, fmt.Sprintf("%d %s %.4s %d %d", now, action, who, a, b))
	if len(l.log) > 12 {
		l.log = l.log[1:]
	}
	function := string(action[0]-32) + action[1:]
	got, text := l.call(l.T, boxes, method, args...)
	reason := ""
	if err != nil {
		reason = err.Error()
	}
	if text != reason {
		l.wrong(function, "refused with %q, want %q", text, reason)
	} else if want != nil && got != want {
		l.wrong(function, "%v, want %v", got, want)
	}
	if err == nil && action != "end" {
		l.same(function, who)
	}
	if !l.balanced() || !l.fair() {
		l.Fatal("the model breaks its own rules: ", l.log)
	}
}

func words(b []byte) (out []uint64) {
	for ; len(b) >= 8; b = b[8:] {
		out = append(out, binary.BigEndian.Uint64(b))
	}
	return out
}

// split is a sum modulo 2^128 as two words.
func split(x *big.Int) (uint64, uint64) {
	low := new(big.Int).And(x, number(full)).Uint64()
	return new(big.Int).And(new(big.Int).Rsh(x, 64), number(full)).Uint64(), low
}

// same compares the stored bytes with the model.
func (l *ledgerPool) same(function string, who types.Address) {
	l.Helper()
	high, low := split(l.sum)
	want := []uint64{l.total().Uint64(), high, low, l.rest.Uint64(), l.unpaid().Uint64(), l.held, l.amount, l.released, l.elapsed, l.span, l.last}
	got := words(l.box(l.T, poolBox(l.pool)))
	if len(got) == len(want) && l.amount == l.released {
		got[8] = want[8] // the time of a stream that has ended says nothing
	}
	if !slices.Equal(got, want) {
		l.wrong(function, "the pool is %d, want %d", got, want)
		return
	}
	stored := l.box(l.T, memberBox(l.pool, who))
	m := l.members[who]
	if m == nil {
		if stored != nil {
			l.wrong(function, "an empty member has a box: %d", words(stored))
		}
		return
	}
	high, low = split(m.mark)
	earned, rest := split(m.seen)
	if want := []uint64{m.shares, high, low, earned, rest}; !slices.Equal(words(stored), want) {
		l.wrong(function, "the member is %d, want %d", words(stored), want)
	}
}

// ask compares all readers.
func (l *ledgerPool) ask(who types.Address) {
	l.Helper()
	now := l.Node.Now(l.T)
	l.until(now) // without a change on the ledger, which has to give the same later
	m := l.members[who]
	shares := uint64(0)
	if m != nil {
		shares = m.shares
	}
	for _, row := range []struct {
		method string
		args   []any
		want   any
	}{
		{"claimable", []any{l.pool, who}, l.claimable(who)}, {"shares", []any{l.pool, who}, shares}, {"known", []any{l.pool, who}, m != nil},
		{"total", []any{l.pool}, l.total().Uint64()}, {"unpaid", []any{l.pool}, l.unpaid().Uint64()},
	} {
		if got, text := l.call(l.T, names(l.pool, who), row.method, row.args...); text != "" || got != row.want {
			l.wrong(string(row.method[0]-32)+row.method[1:], "%v %s, want %v", got, text, row.want)
		}
	}
}

func openPool(t *testing.T, a boxed, pool uint64) *ledgerPool {
	t.Helper()
	l := &ledgerPool{boxed: a, T: t, income: newIncome(), pool: pool}
	if _, text := a.call(t, [][]byte{poolBox(pool)}, "start", pool); text != "" {
		t.Fatal("WRONG rewards.Start: ", text)
	}
	return l
}

// empty takes everybody out. Then nothing may be left, not even a part of a unit.
func (l *ledgerPool) empty() {
	l.Helper()
	for _, who := range l.known() {
		if m := l.members[who]; m.shares > 0 {
			l.do("remove", who, m.shares, 0)
		}
		if l.members[who] != nil {
			l.do("take", who, 0, 0)
		}
	}
	if l.pool%2 == 0 { // End returns the same without it
		l.do("stop", types.Address{}, 0, 0)
	}
	if l.unpaid().Cmp(number(l.waiting())) != 0 || l.rest.Sign() != 0 || len(l.members) != 0 {
		l.wrong("Stop", "%d units and %d parts are left", l.unpaid(), l.rest)
	}
	l.do("end", types.Address{}, 0, 0)
	if l.box(l.T, poolBox(l.pool)) != nil {
		l.wrong("End", "the box of the pool is still there")
	}
}

func accounts(n int) (all []types.Address) {
	for range n {
		all = append(all, crypto.GenerateAccount().Address)
	}
	return all
}

// TestRewardsRandom compares random actions with the model after each step: small
// numbers, and shares and amounts up to 2^64-1 with gaps of time of many years.
func TestRewardsRandom(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "rewards/testdata/library.go", 100_000_000)
		steps := 120
		if testing.Short() {
			steps = 40
		}
		for seed := range uint64(6) {
			r := rand.New(rand.NewPCG(seed, 292))
			l := openPool(t, a, seed*full/5)
			who := accounts(4)
			size := func(room uint64) uint64 {
				switch r.IntN(6) {
				case 0:
					return 0
				case 1:
					return 1
				case 2:
					return room // all that fits
				case 3:
					if room < full {
						return room + 1
					}
					return full
				}
				if seed%2 == 0 {
					return r.Uint64N(1000)
				}
				return r.Uint64() >> r.IntN(64)
			}
			gap := []uint64{100, 1 << 28}[seed%2]
			for range steps {
				if r.IntN(3) == 0 { // otherwise the time stands still
					n.Until(t, n.Now(t)+r.Uint64N(gap))
				}
				w := who[r.IntN(len(who))]
				shares := uint64(0)
				if m := l.members[w]; m != nil {
					shares = m.shares
				}
				switch r.IntN(12) {
				case 0, 1, 2:
					l.do("add", w, size(full-l.total().Uint64()), 0)
				case 3, 4:
					l.do("remove", w, size(shares), 0)
				case 5, 6, 7:
					l.do("take", w, 0, 0)
				case 8:
					l.do("share", w, size(full-l.unpaid().Uint64()), 0)
				case 9:
					l.do("stream", w, size(full-l.unpaid().Uint64()), size(gap))
				case 10:
					l.ask(w)
				case 11:
					if r.IntN(4) == 0 {
						l.do("stop", w, 0, 0)
					}
					l.do("end", w, 0, 0)
					if _, err := l.end(); err == nil {
						again := openPool(t, a, l.pool)
						again.log, l = l.log, again
					}
				}
				if t.Failed() {
					return
				}
			}
			l.empty()
			if t.Failed() {
				return
			}
		}
	})
}

// TestRewardsEdges has the cases at the limits, with results that are written down
// here and do not come from the model alone.
func TestRewardsEdges(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "rewards/testdata/library.go", 100_000_000)
		who := accounts(3)
		pool := uint64(100)
		open := func() *ledgerPool { pool++; return openPool(t, a, pool) }
		refuse := func(l *ledgerPool, function, want, method string, args ...any) {
			t.Helper()
			if _, text := a.call(t, names(l.pool, who[0]), method, append([]any{l.pool}, args...)...); text != want {
				l.wrong(function, "refused with %q, want %q", text, want)
			}
		}
		holds := func(l *ledgerPool, function string, w types.Address, want uint64) {
			t.Helper()
			l.ask(w)
			if got := l.claimable(w); got != want {
				l.wrong(function, "%d claimable, want %d", got, want)
			}
		}

		// A pool that was never started.
		none := &ledgerPool{boxed: a, T: t, income: newIncome(), pool: 99}
		for method, args := range map[string][]any{
			"end": nil, "add": {who[0], 1}, "remove": {who[0], 0}, "take": {who[0]}, "share": {1}, "stream": {1, 1},
			"stop": nil, "claimable": {who[0]}, "total": nil, "unpaid": nil,
		} {
			refuse(none, string(method[0]-32)+method[1:], errPool.Error(), method, args...)
		}

		// One share next to 2^64-2, and the highest income.
		l := open()
		refuse(l, "Start", errStarted.Error(), "start")
		l.do("add", who[0], 1, 0)
		l.do("add", who[1], full-1, 0)
		l.do("add", who[2], 1, 0) // refused, one too many
		l.do("share", who[0], full, 0)
		l.do("share", who[0], 1, 0) // refused
		holds(l, "Share", who[0], 1)
		holds(l, "Share", who[1], full-1)
		l.do("take", who[1], 0, 0)
		l.do("take", who[1], 0, 0) // the same round again, nothing left
		l.do("remove", who[1], full, 0)
		l.do("remove", who[1], full-1, 0)
		l.do("remove", who[1], 1, 0) // refused, no member
		l.do("end", who[1], 0, 0)    // refused
		l.empty()

		// A single share gets 2^64-1 again and again, so the sum passes 2^128.
		l = open()
		l.do("add", who[0], 1, 0)
		l.do("share", who[0], 1, 0)
		l.do("take", who[0], 0, 0)
		for range 3 {
			l.do("share", who[0], full, 0)
			l.do("take", who[0], 0, 0)
		}
		if l.sum.BitLen() <= 128 {
			t.Fatal("the sum does not pass 2^128")
		}
		l.empty()

		// 100 units for three equal members: a third each, and no unit gets lost.
		l = open()
		for _, w := range who {
			l.do("add", w, 5, 0)
		}
		for range 3 {
			l.do("share", who[0], 100, 0)
			l.do("take", who[0], 0, 0) // 33, 33 and 34, the fractions stay
		}
		if l.taken.Uint64() != 100 {
			l.wrong("Take", "%d in three parts, want 100", l.taken)
		}
		holds(l, "Take", who[1], 100)
		// One unit for each, but 3/15 has no end in binary. The part that is missing
		// waits in the pool for the next division.
		l.do("share", who[0], 3, 0)
		holds(l, "Share", who[0], 0)
		l.do("share", who[0], 12, 0)
		holds(l, "Share", who[0], 5)
		l.empty()

		// Two members leave with half a unit each. Together that is a unit, which the
		// pool gets back after the last one has left. It does not hold up the end.
		l = open()
		l.do("add", who[0], 3, 0)
		l.do("add", who[1], 3, 0)
		l.do("share", who[0], 1, 0)
		l.do("remove", who[0], 3, 0)
		l.do("remove", who[1], 3, 0)
		if l.waiting() != 1 {
			t.Fatal("the halves are no unit")
		}
		l.do("end", who[0], 0, 0)

		// What waits for a member comes back too. What one has earned is refused.
		l = open()
		l.do("add", who[0], 1, 0)
		l.do("share", who[0], 5, 0)
		l.do("remove", who[0], 1, 0)
		l.do("stream", who[0], 1000, 100)
		n.Until(t, n.Now(t)+50)
		l.do("share", who[0], 20, 0)
		l.do("end", who[0], 0, 0) // refused
		l.do("take", who[0], 0, 0)
		if got, _ := l.end(); got != 1020 {
			l.wrong("End", "%d come back, want 1020", got)
		}
		l.do("end", who[0], 0, 0)

		// An unknown member has nothing, and asking makes no box.
		l = open()
		l.do("take", who[0], 0, 0)
		l.do("add", who[0], 0, 0)
		l.do("remove", who[0], 0, 0)
		l.ask(who[0])
		if boxes := must[[][]byte](t)(a.boxes()); len(boxes) != 1 {
			l.wrong("Take", "%d boxes", len(boxes))
		}

		// Income without members waits for the first one, and only for that one.
		l.do("share", who[0], 20, 0)
		l.do("share", who[0], 30, 0)
		l.do("add", who[0], 1, 0)
		l.do("add", who[1], 1_000_000, 0)
		holds(l, "Share", who[0], 50)
		holds(l, "Share", who[1], 0)
		l.empty()

		// A stream: nothing in its first moment, even for a member alone, a line in
		// between, and nothing after its end. It waits while nobody is there.
		l = open()
		l.do("stream", who[0], 1000, 0) // refused
		l.do("stream", who[0], 1000, 100)
		began := n.Now(t)
		n.Until(t, began+40)
		l.do("add", who[0], 7, 0)
		holds(l, "Stream", who[0], 0)
		n.Until(t, began+65)
		holds(l, "Stream", who[0], 249) // a quarter, but 250/7 has no end
		l.do("remove", who[0], 7, 0)
		n.Until(t, began+1000)
		l.do("add", who[1], 1, 0)
		n.Until(t, began+1050)
		holds(l, "Stream", who[1], 500)
		n.Until(t, began+2000)
		holds(l, "Stream", who[1], 750)
		holds(l, "Stream", who[0], 249)
		l.empty()

		// A stream is merged with the rest of the one before.
		l = open()
		l.do("add", who[0], 1, 0)
		l.do("stream", who[0], 1000, 100)
		n.Until(t, n.Now(t)+50)
		l.do("stream", who[0], 100, 60)
		holds(l, "Stream", who[0], 500)
		n.Until(t, n.Now(t)+30)
		holds(l, "Stream", who[0], 800)
		l.do("stop", who[0], 0, 0)
		if l.taken.Uint64() != 300 {
			l.wrong("Stop", "%d, want 300", l.taken)
		}
		n.Until(t, n.Now(t)+30)
		holds(l, "Stop", who[0], 800)
		l.empty()

		// The longest stream with the most units, and a long time without a call.
		l = open()
		l.do("add", who[0], full, 0)
		l.do("stream", who[0], full, full)
		n.Until(t, n.Now(t)+1<<32)
		holds(l, "Stream", who[0], 1<<32-1)
		l.do("take", who[0], 0, 0)
		l.empty()

		if boxes := must[[][]byte](t)(a.boxes()); len(boxes) != 0 {
			t.Errorf("WRONG rewards.End: %d boxes are left", len(boxes))
		}
	})
}

// TestRewardsOrder lets two pools with the same members and income run side by
// side in the same groups. In one of them somebody calls all the time. The
// members must get the same, apart from one unit.
func TestRewardsOrder(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "rewards/testdata/library.go", 100_000_000)
		who := accounts(3)
		r := rand.New(rand.NewPCG(9, 9))
		each := func(method string, w types.Address, args ...any) {
			t.Helper()
			quiet, busy := append([]any{0}, args...), append([]any{1}, args...)
			a.together(t, a.params(t, names(0, w), method, quiet...), a.params(t, names(1, w), method, busy...))
		}
		each("start", who[0])
		each("add", who[0], who[0], 3)
		each("add", who[1], who[1], 1000)
		each("stream", who[0], 1000, 20_000) // a unit in 20 seconds
		taken := map[types.Address]uint64{}
		visit := func() {
			w := who[r.IntN(2)]
			got, text := a.call(t, names(1, w), "take", 1, w)
			if text != "" {
				t.Fatal("WRONG rewards.Take: ", text)
			}
			taken[w] += got.(uint64)
		}
		for i := range 100 {
			n.Until(t, n.Now(t)+1+r.Uint64N(100))
			visit()
			if i == 50 {
				each("add", who[2], who[2], 500)
				each("share", who[0], 77)
			}
		}
		n.Until(t, n.Now(t)+20_000)
		sum := uint64(0)
		for _, w := range who {
			got := a.together(t, a.params(t, names(0, w), "take", 0, w), a.params(t, names(1, w), "take", 1, w))
			quiet, busy := got[0].(uint64), got[1].(uint64)+taken[w]
			if quiet > busy+1 || busy > quiet+1 {
				t.Errorf("WRONG rewards.Take: %d with many calls, %d with few", busy, quiet)
			}
			sum += busy
		}
		if sum > 1077 || sum < 1075 {
			t.Errorf("WRONG rewards.Take: %d of 1077", sum)
		}
	})
}

// TestRewardsSniper joins right before an income and leaves right after it, all in
// one group. With Share this takes nearly all of it. With Stream it gets nothing.
func TestRewardsSniper(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "rewards/testdata/library.go", 100_000_000)
		who := accounts(2)
		member, sniper := who[0], who[1]
		attack := func(pool uint64, income string, args ...any) uint64 {
			openPool(t, a, pool).do("add", member, 1000, 0)
			got := a.together(t,
				a.params(t, names(pool, sniper), "add", pool, sniper, 999_000),
				a.params(t, names(pool, member), income, append([]any{pool}, args...)...),
				a.params(t, names(pool, sniper), "remove", pool, sniper, 999_000),
				a.params(t, names(pool, sniper), "take", pool, sniper))
			return got[3].(uint64)
		}
		if got := attack(1, "share", 10_000); got != 9_989 {
			t.Errorf("WRONG rewards.Share: the sniper gets %d, the README says 9,989", got)
		}
		if got := attack(2, "stream", 10_000, 100); got != 0 {
			t.Errorf("WRONG rewards.Stream: the sniper gets %d", got)
		}
		n.Until(t, n.Now(t)+100)
		if got, _ := a.call(t, names(2, member), "take", 2, member); got != uint64(10_000) {
			t.Errorf("WRONG rewards.Stream: the member gets %v", got)
		}
	})
}

// TestRewardsKeys: no two things can have one box. The names on the ledger are the
// ones that this test builds, so what holds for these holds for the program.
func TestRewardsKeys(t *testing.T) {
	n := tealtest.Start(t)
	a := create(t, n, 14, "rewards/testdata/library.go", 100_000_000)
	const prefix = "rewards_"
	var tricky types.Address
	copy(tricky[:], "rewards_p_rewards_m_rewards_p___")
	pools := []uint64{0, 1, full, binary.BigEndian.Uint64([]byte("rewards_")), binary.BigEndian.Uint64([]byte("mrewards"))}
	seen := map[string]bool{}
	for _, pool := range pools {
		l := openPool(t, a, pool)
		l.do("add", tricky, 1, 0)
		l.do("add", types.Address{}, 1, 0)
		for _, name := range [][]byte{poolBox(pool), memberBox(pool, tricky), memberBox(pool, types.Address{})} {
			if seen[string(name)] || !bytes.HasPrefix(name, []byte(prefix)) {
				t.Errorf("WRONG rewards.Start: the name %q", name)
			}
			seen[string(name)] = true
		}
	}
	stored := must[[][]byte](t)(a.boxes())
	if len(stored) != len(seen) {
		t.Errorf("WRONG rewards.Start: %d boxes, want %d", len(stored), len(seen))
	}
	for _, name := range stored {
		if !seen[string(name)] {
			t.Errorf("WRONG rewards.Start: unknown box %q", name)
		}
	}
	// A name with its prefix is longer than every other one that begins it, and the
	// byte behind the prefix differs. So a contract that leaves the prefix alone
	// has no such name, whatever its own keys are.
	if got, want := len(poolBox(0)), len(prefix)+1+8; got != want {
		t.Error(got)
	}
	balances, _ := a.call(t, nil, "balances")
	want := []any{2500 + 400*uint64(len(poolBox(0))+len(a.box(t, poolBox(0)))), 2500 + 400*uint64(len(memberBox(0, tricky))+len(a.box(t, memberBox(0, tricky))))}
	if !slices.Equal(balances.([]any), want) {
		t.Errorf("WRONG rewards.Start: %v for the boxes, want %v", balances, want)
	}
}
