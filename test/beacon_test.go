package test

import (
	"bytes"
	"crypto/sha512"
	"encoding/binary"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

func be(x uint64) []byte { return binary.BigEndian.AppendUint64(nil, x) }

func drawBox(draw uint64) []byte { return append([]byte("beacon_r"), be(draw)...) }

// publishedAfter is the first multiple of eight at least 16 rounds later, found by
// counting.
func publishedAfter(round uint64) uint64 {
	for r := round + 16; ; r++ {
		if r%8 == 0 {
			return r
		}
	}
}

// drawn is what the stand-in gives for a draw of an application.
func drawn(round, app, draw uint64) []byte {
	h := sha512.Sum512_256(slices.Concat(be(round), be(app), be(draw)))
	return h[:]
}

// picked is number i of a value: the first 128 bits of a hash modulo n.
func picked(value []byte, i, n uint64) uint64 {
	h := sha512.Sum512_256(append(bytes.Clone(value), be(i)...))
	return new(big.Int).Mod(new(big.Int).SetBytes(h[:16]), number(n)).Uint64()
}

// source is a stand-in for the beacon.
type source struct{ boxed }

func newSource(t *testing.T, n *tealtest.Node, version int) source {
	return source{create(t, n, version, "beacon/testdata/standin.go", 0)}
}

// asks calls an application that calls the beacon.
func (a boxed) asks(t testing.TB, s source, from crypto.Account, fee uint64, boxes [][]byte, method string, args ...any) (any, string) {
	t.Helper()
	a.from = from
	p := a.params(t, boxes, method, args...)
	p.ForeignApps = []uint64{s.ID}
	p.SuggestedParams.Fee = types.MicroAlgos(fee)
	r, err := a.Send(p)
	return r.ReturnValue, refusal(t, err)
}

func pass(t testing.TB, n *tealtest.Node, rounds uint64) {
	t.Helper()
	for range rounds {
		n.Pay(t, n.Faucet.Address, 0)
	}
}

// TestBeacon compares random actions on several draws with what the package
// should do, while the beacon works, after it has forgotten rounds, and after it
// has stopped.
func TestBeacon(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		s := newSource(t, n, version)
		a := create(t, n, version, "beacon/testdata/library.go", 1_000_000)
		fixed := map[uint64]uint64{} // the round of each draw
		stopped := uint64(1 << 62)
		seen := map[string]bool{}
		do := func(action string, draw uint64) {
			t.Helper()
			now := n.Round(t) + 1 // the round of the call
			args := []any{draw}
			if action != "fix" && action != "round" {
				args = []any{s.ID, draw}
			}
			got, text := a.asks(t, s, a.from, 2000, [][]byte{drawBox(draw)}, action, args...)
			round, known := fixed[draw]
			has := known && round < now && round < stopped && now <= round+1500
			missed := known && now > round+1000 && !has
			var want any
			reason := ""
			switch action {
			case "fix":
				if known {
					reason = "the draw has a round already"
				} else {
					fixed[draw] = publishedAfter(now)
					want = fixed[draw]
				}
			case "round":
				want = round
			case "draw":
				want = drawn(round, a.ID, draw)
				if known && now <= round {
					reason = "the round of the draw is still to come"
				} else if !has {
					reason = "no value"
				} else {
					delete(fixed, draw)
				}
			case "missed":
				want = missed
			case "drop", "renew":
				if !missed {
					reason = "the draw is not missed"
				} else if delete(fixed, draw); action == "renew" {
					fixed[draw] = publishedAfter(now)
					want = fixed[draw]
				}
			}
			if !known && action != "fix" {
				reason = "the draw has no round"
			}
			name := string(action[0]-32) + action[1:]
			if text != reason {
				t.Fatalf("WRONG beacon.%s: refused with %q, want %q in round %d for %d", name, text, reason, now, round)
			}
			if reason != "" || want == nil {
				return
			}
			if value, ok := want.([]byte); ok {
				if !bytes.Equal(byteResult(got), value) {
					t.Fatalf("WRONG beacon.%s: %x, want %x", name, got, value)
				}
				if seen[string(value)] {
					t.Fatalf("WRONG beacon.%s: the same value twice", name)
				}
				seen[string(value)] = true
			} else if got != want {
				t.Fatalf("WRONG beacon.%s: %v, want %v in round %d", name, got, want, now)
			}
		}
		r := rand.New(rand.NewPCG(uint64(version), 7))
		actions := []string{"fix", "round", "draw", "missed", "drop", "renew"}
		wander := func(steps int) {
			t.Helper()
			for range steps {
				do(actions[r.IntN(len(actions))], uint64(r.IntN(3)))
				pass(t, n, r.Uint64N(9))
			}
		}
		// The edges of one draw, each in the last round before and the first one after.
		at := func(round uint64) { pass(t, n, round-n.Round(t)-1) }
		do("fix", 9)
		do("fix", 9)
		do("fix", 1<<64-1)
		first := fixed[9]
		at(first)
		do("draw", 9)
		do("missed", 9)
		do("draw", 1<<64-1)
		do("draw", 1<<64-1)
		at(first + 1001) // the beacon still has it
		for _, action := range []string{"missed", "drop", "renew"} {
			do(action, 9)
		}
		at(first + 1500)
		do("missed", 9)
		do("missed", 9) // forgotten, and only now it is missed
		do("draw", 9)
		do("renew", 9)
		do("drop", 9)

		wander(60)
		if _, text := s.call(t, nil, "stop"); text != "" {
			t.Fatal(text)
		}
		stopped = n.Round(t)
		for draw := range uint64(3) {
			if _, known := fixed[draw]; !known {
				do("fix", draw)
			}
		}
		wander(20)
		last := slices.Max([]uint64{fixed[0], fixed[1], fixed[2]})
		late := uint64(slices.Index([]uint64{fixed[0], fixed[1], fixed[2]}, last))
		at(last + 1000)
		do("missed", late) // not yet, and one round later it is
		do("missed", late)
		do("missed", 0)
		do("missed", 1)
		do("missed", 2)
		do("drop", 0)
		do("renew", 1)
		do("draw", 2)
		wander(10)

		// A source that is no such beacon.
		wrong := newSource(t, n, version)
		if _, text := wrong.call(t, nil, "shorten"); text != "" {
			t.Fatal(text)
		}
		do("fix", 5)
		at(fixed[5] + 1)
		if _, text := a.asks(t, wrong, a.from, 2000, [][]byte{drawBox(5)}, "draw", wrong.ID, 5); text != "the beacon gave no value of 32 bytes" {
			t.Errorf("WRONG beacon.Draw: %q for a short value", text)
		}
		balance, _ := a.call(t, nil, "drawBalance")
		if want := 2500 + 400*uint64(len(drawBox(5))+len(a.box(t, drawBox(5)))); balance != want {
			t.Errorf("WRONG beacon.Fix: %v for the box, want %d", balance, want)
		}
		if !bytes.HasPrefix(drawBox(5), []byte("beacon_")) {
			t.Error("the prefix")
		}
	})
}

func byteResult(v any) (b []byte) {
	if all, ok := v.([]any); ok {
		for _, x := range all {
			b = append(b, x.(byte))
		}
		return b
	}
	b, _ = v.([]byte)
	return b
}

// TestBeaconPick compares numbers with big integers, and looks whether each of a
// few results comes up about as often as the others.
func TestBeaconPick(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "beacon/testdata/library.go", 0)
		r := rand.New(rand.NewPCG(3, 3))
		value := make([]byte, 32)
		for range 12 {
			for i := range value {
				value[i] = byte(r.Uint32())
			}
			for _, n := range []uint64{1, 2, 10, 1<<63 + 1, full, 1 + r.Uint64()>>r.IntN(64)} {
				i := r.Uint64() >> r.IntN(64)
				if got, text := a.call(t, nil, "pick", value, i, n); text != "" || got != picked(value, i, n) {
					t.Fatalf("WRONG beacon.Pick: %v %s, want %d", got, text, picked(value, i, n))
				}
			}
		}
		if _, text := a.call(t, nil, "pick", value, 0, 0); text != "the range is empty" {
			t.Errorf("WRONG beacon.Pick: %q for an empty range", text)
		}
		counts := make([]int, 6)
		for i := range uint64(6000) {
			counts[picked(value, i, 6)]++
		}
		if slices.Min(counts) < 850 || slices.Max(counts) > 1150 {
			t.Errorf("WRONG beacon.Pick: %d", counts)
		}
	})
}

const ticketBalance = 2500 + 400*41

func ticketBox(ticket uint64) []byte { return append([]byte("t"), be(ticket)...) }

type raffle struct {
	boxed
	*testing.T
	source
	n      *tealtest.Node
	buyers []crypto.Account
	owners []int // the buyer of each ticket
	price  uint64
	until  uint64
}

func openRaffle(t *testing.T, n *tealtest.Node, version, tickets int) *raffle {
	t.Helper()
	x := &raffle{T: t, n: n, source: newSource(t, n, version), price: 250_000}
	x.until = n.Now(t) + 500
	x.boxed = create(t, n, version, "beacon/testdata/raffle.go", 100_000+12_100, x.source.ID, x.price, x.until)
	for range 3 {
		x.buyers = append(x.buyers, n.Account(t, 5_000_000))
	}
	for i := range tickets {
		who := i * i % 3
		p := x.request(x.buyers[who], ticketBox(uint64(i)), "buy", n.Payment(t, x.buyers[who], x.boxed.Address(), x.price+ticketBalance))
		r, err := x.boxed.Send(p)
		if err != nil || r.ReturnValue != uint64(i) {
			t.Fatal("WRONG raffle: ", r.ReturnValue, err)
		}
		x.owners = append(x.owners, who)
	}
	return x
}

func (x *raffle) request(from crypto.Account, box []byte, method string, args ...any) transaction.AddMethodCallParams {
	x.Helper()
	a := x.boxed
	a.from = from
	p := a.params(x.T, [][]byte{drawBox(0), box}, method, args...)
	p.ForeignApps = []uint64{x.source.ID}
	for _, b := range x.buyers {
		if b.Address != from.Address {
			p.ForeignAccounts = append(p.ForeignAccounts, b.Address.String())
		}
	}
	p.SuggestedParams.Fee = 3000
	return p
}

// as is a call of a stranger, who can do all but buy for others and delete.
func (x *raffle) as(want string, box []byte, method string, args ...any) any {
	x.Helper()
	r, err := x.boxed.Send(x.request(x.boxed.from, box, method, args...))
	if text := refusal(x.T, err); text != want {
		x.Fatalf("WRONG raffle: %s is refused with %q, want %q", method, text, want)
	}
	return r.ReturnValue
}

func (x *raffle) balances() (all []uint64) {
	x.Helper()
	for _, b := range x.buyers {
		all = append(all, x.n.Balance(x.T, b.Address))
	}
	return all
}

func (x *raffle) finish(want string) {
	x.Helper()
	p := x.request(x.boxed.from, nil, "")
	p.BoxReferences = nil
	p.OnComplete = types.DeleteApplicationOC
	_, err := x.boxed.Send(p)
	if text := refusal(x.T, err); text != want {
		x.Fatalf("WRONG raffle: the deletion is refused with %q, want %q", text, want)
	}
	if want == "" && x.n.Balance(x.T, x.boxed.Address()) != 0 {
		x.Fatal("WRONG raffle: money is left")
	}
}

// TestBeaconRaffleBusy lets somebody else buy between the look at the number of
// tickets and the call. The box that was named is then that of another ticket.
func TestBeaconRaffleBusy(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		x := openRaffle(t, n, version, 1)
		for _, row := range []struct {
			boxes uint64
			want  string
		}{{1, "trap at tickets[ticket] = txn.Sender"}, {8, ""}} {
			a, sold := x.boxed, x.boxed.Global(t, "sold").(uint64)
			var names [][]byte
			for i := range row.boxes {
				names = append(names, ticketBox(sold+i))
			}
			x.as("", ticketBox(sold), "buy", n.Payment(t, a.from, a.Address(), x.price+ticketBalance))
			a.from = x.buyers[0]
			if _, text := a.call(t, names, "buy", n.Payment(t, a.from, a.Address(), x.price+ticketBalance)); text != row.want {
				t.Fatalf("WRONG raffle: %q with %d boxes, want %q", text, row.boxes, row.want)
			}
		}
	})
}

// TestBeaconRaffle runs the example to both of its ends. All money goes where it
// belongs, to the unit.
func TestBeaconRaffle(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		const tickets = 7
		x := openRaffle(t, n, version, tickets)
		x.as("still open or closed already", nil, "close")
		x.as("not closed or drawn already", nil, "draw")
		x.as("not closed or drawn already", nil, "miss")
		x.as("no winner or paid already", nil, "claim")
		x.as("not drawn yet", ticketBox(0), "refund", 0)
		x.finish("tickets are left")
		buy := func(want string, from, by crypto.Account, amount uint64) {
			t.Helper()
			_, err := x.boxed.Send(x.request(by, ticketBox(tickets), "buy", n.Payment(t, from, x.boxed.Address(), amount)))
			if text := refusal(t, err); text != want {
				t.Fatalf("WRONG raffle: %q, want %q", text, want)
			}
		}
		buy("wrong amount", x.buyers[0], x.buyers[0], x.price)
		buy("wrong sender", x.buyers[0], x.buyers[1], x.price+ticketBalance)
		n.Until(t, x.until)
		buy("too late", x.buyers[0], x.buyers[0], x.price+ticketBalance)
		// A round in which the first and the second pick are not the same ticket.
		pick := func(round, i uint64) uint64 { return picked(drawn(round, x.boxed.ID, 0), i, tickets) }
		for next := publishedAfter(n.Round(t) + 1); pick(next, 0) == pick(next, 1); next = publishedAfter(n.Round(t) + 1) {
			pass(t, n, 1)
		}
		now := n.Round(t) + 1
		round := x.as("", nil, "close")
		if round != publishedAfter(now) {
			t.Fatalf("WRONG raffle: round %v, want %d", round, publishedAfter(now))
		}
		x.as("still open or closed already", nil, "close")
		x.as("the round of the draw is still to come", ticketBox(0), "draw")
		x.as("not drawn yet", ticketBox(0), "refund", 0)
		pass(t, n, round.(uint64)-n.Round(t))
		x.as("the draw is not missed", nil, "miss")
		ticket := picked(drawn(round.(uint64), x.boxed.ID, 0), 0, tickets)
		won := x.owners[ticket]
		if who := x.as("", ticketBox(ticket), "draw"); !bytes.Equal(byteResult(who), x.buyers[won].Address[:]) {
			t.Fatalf("WRONG raffle: winner %v, want %d", who, won)
		}
		x.as("not closed or drawn already", ticketBox(ticket), "draw")
		x.as("not closed or drawn already", nil, "miss")
		want := x.balances()
		want[won] += tickets * x.price
		x.as("", nil, "claim")
		x.as("no winner or paid already", nil, "claim")
		for i, who := range x.owners {
			x.finish("tickets are left")
			x.as("", ticketBox(uint64(i)), "refund", i)
			want[who] += ticketBalance
		}
		if got := x.balances(); !slices.Equal(got, want) {
			t.Fatalf("WRONG raffle: %d, want %d", got, want)
		}
		x.finish("")

		// The prize stays until it is claimed, also without tickets.
		x = openRaffle(t, n, version, 1)
		n.Until(t, x.until)
		round = x.as("", nil, "close")
		pass(t, n, round.(uint64)-n.Round(t))
		x.as("", ticketBox(0), "draw")
		x.as("", ticketBox(0), "refund", 0)
		x.finish("the prize is left")
		want = x.balances()
		want[x.owners[0]] += x.price
		x.as("", nil, "claim")
		if got := x.balances(); !slices.Equal(got, want) {
			t.Fatalf("WRONG raffle: %d after the claim, want %d", got, want)
		}
		x.finish("")

		// The beacon stops. Everybody gets everything back.
		x = openRaffle(t, n, version, tickets)
		want = x.balances()
		for _, who := range x.owners {
			want[who] += x.price + ticketBalance
		}
		n.Until(t, x.until)
		x.source.call(t, nil, "stop")
		round = x.as("", nil, "close")
		pass(t, n, round.(uint64)+1000-n.Round(t)-1)
		x.as("the draw is not missed", nil, "miss")
		x.as("no value", ticketBox(0), "draw")
		pass(t, n, 1)
		x.as("", nil, "miss")
		x.as("no winner or paid already", nil, "claim")
		for i := range x.owners {
			x.as("", ticketBox(uint64(i)), "refund", i)
		}
		if got := x.balances(); !slices.Equal(got, want) {
			t.Fatalf("WRONG raffle: %d, want %d", got, want)
		}
		x.finish("")

		// Rules without a price or with a time that is over, and a stranger.
		for _, rules := range [][]any{{x.source.ID, 0, n.Now(t) + 1}, {x.source.ID, 1, n.Now(t)}} {
			_, err := n.Create(x.boxed.Contract, x.boxed.from, "create", rules...)
			if text := refusal(t, err); text != "bad rules" {
				t.Fatalf("WRONG raffle: %q for the rules %d", text, rules)
			}
		}

		// Without a ticket there is nothing to draw.
		x = openRaffle(t, n, version, 0)
		n.Until(t, x.until)
		x.as("no tickets", nil, "close")
		creator := x.boxed.from
		x.boxed.from = x.buyers[0]
		x.finish("only the creator")
		x.boxed.from = creator
		x.finish("")
	})
}
