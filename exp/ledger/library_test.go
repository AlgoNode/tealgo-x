package ledger

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/client/v2/common/models"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"tealgo.dev/x/exp"
)

// TestLibrary calls every exported function of the packages with raw arguments
// and compares it with the Go reference. An input that one check refuses is
// valid in all other ways. A complaint names the function, and
// exp/mutants.sh needs it for each broken copy, whose module
// CRYPTOLAB_BROKEN names. For a copy of an example contract the test of that
// contract runs instead. It has the name of the package of the contract.
func TestLibrary(t *testing.T) {
	if module != whole {
		for name, check := range contracts {
			t.Run(name, check)
		}
	}
	n := tealtest.Start(t)
	user := n.Account(t, 100_000_000)
	for _, p := range []struct {
		name  string
		check func(*library)
	}{
		{"contingent", (*library).contingent}, {"fairshare", (*library).fairshare}, {"matching", (*library).matching},
		{"netting", (*library).netting}, {"quota", (*library).quota}, {"reserves", (*library).reserves}, {"rewards", (*library).rewards},
	} {
		t.Run(p.name, func(t *testing.T) {
			c := build(t, "library/"+p.name)
			p.check(&library{
				T: t, App: must[*tealtest.App](t)(n.Create(c, user, "create")), name: p.name, from: user,
				noise: rand.New(rand.NewPCG(7, 7)), called: map[string]bool{},
			})
		})
	}
}

// whole is the root of the repository, and module that or a broken copy.
const whole = "../.."

var module = cmp.Or(os.Getenv("CRYPTOLAB_BROKEN"), whole)

// build compiles a contract of testdata.
func build(t *testing.T, name string) *tealtest.Contract {
	t.Helper()
	return tealtest.Build(t, module+"/exp/testdata/"+name+".go", nil)
}

type library struct {
	*testing.T
	*tealtest.App
	name   string
	from   crypto.Account
	noise  *rand.Rand // repeatable
	called map[string]bool
}

// refusal is the text of the check that stops a call.
type refusal string

// many are the results of a function with several.
type many []any

func (c *library) wrong(function, format string, args ...any) {
	c.Helper()
	c.Errorf("WRONG "+c.name+"."+function+": "+format, args...)
}

// want simulates a call with all the budget that a simulation can have.
func (c *library) want(function string, want any, args ...any) {
	c.Helper()
	p := must[transaction.AddMethodCallParams](c.T)(c.Params(c.from, string(function[0]|0x20)+function[1:], args...))
	var g transaction.AtomicTransactionComposer
	if err := tealtest.Add(&g, p); err != nil {
		c.Fatal(err)
	}
	r := must[transaction.SimulateResult](c.T)(g.Simulate(c.Context(), c.Node.Algod, models.SimulateRequest{ExtraOpcodeBudget: 320_000}))
	reason, refused := want.(refusal)
	if text := r.SimulateResponse.TxnGroups[0].FailureMessage; text != "" {
		var f *tealtest.Failure
		if !errors.As(c.Node.Explain(errors.New(text)), &f) {
			c.Fatal(text)
		}
		if !refused {
			c.wrong(function, "want %v of %v, got refusal %.300v", want, args, f)
		} else if f.Message != string(reason) {
			c.wrong(function, "want refusal %q, got another one %.300v", string(reason), f)
		}
		return
	}
	if err := r.MethodResults[0].DecodeError; err != nil {
		c.Fatal(err)
	}
	got := r.MethodResults[0].ReturnValue
	switch w := want.(type) {
	case refusal:
		c.wrong(function, "want refusal %q of %v, got %v", string(reason), args, got)
	case []byte:
		if !bytes.Equal(octets(c.T, got), w) {
			c.wrong(function, "want %x of %v, got %x", w, args, octets(c.T, got))
		}
	case many:
		if !reflect.DeepEqual(got, []any(w)) {
			c.wrong(function, "want %v of %v, got %v", w, args, got)
		}
	default:
		if got != want {
			c.wrong(function, "want %v of %v, got %v", want, args, got)
		}
	}
}

const top = uint64(math.MaxUint64)

// overflow is a refusal by an instruction and not by a check.
const overflow = refusal("")

// mask has n bits at random places.
func (c *library) mask(n int) (m uint64) {
	for _, i := range c.noise.Perm(64)[:n] {
		m |= 1 << i
	}
	return m
}

func (c *library) contingent() {
	type u = uint64
	for _, v := range [][2]u{{1, top}, {2, 9}, {64, 1000}, {3, top / 2}} {
		want, _ := exp.ContingentFailureReserve(v[0], v[1])
		c.want("FailureReserve", want, v[0], v[1])
	}
	for _, threshold := range []u{0, 65} {
		c.want("FailureReserve", refusal("invalid threshold"), threshold, u(1))
		c.want("Reserve", refusal("invalid threshold"), threshold, u(1), u(1))
	}
	c.want("FailureReserve", overflow, u(3), top/2+1)
	for _, v := range [][3]u{{3, 10, 14}, {3, 10, 15}, {3, 10, 16}, {1, 7, top}, {64, 5, 1}, {2, top / 2, 1}} {
		want, _ := exp.ContingentReserve(v[0], v[1], v[2])
		c.want("Reserve", want, v[0], v[1], v[2])
	}
	c.want("Reserve", overflow, u(2), top/2+1, u(1))

	// Each lane of the bit count, alone, full and with its neighbors.
	masks := []u{0, 1, 1 << 63, 0x5555555555555555, 0xaaaaaaaaaaaaaaaa, 0x3333333333333333, 0xcccccccccccccccc, 0x0f0f0f0f0f0f0f0f, 0xf0f0f0f0f0f0f0f0, 0xff, 0xff << 56, top}
	for _, n := range []int{5, 17, 31, 32, 45, 63} {
		masks = append(masks, c.mask(n))
	}
	for _, m := range masks {
		n := u(bits.OnesCount64(m))
		if n > 0 {
			c.want("Succeeded", true, m, u(64), n)
		}
		if n > 1 {
			c.want("Succeeded", refusal("too many acceptances"), m, u(64), n-1)
		}
		if n < 64 {
			c.want("Succeeded", false, m, u(64), n+1)
		}
	}
	c.want("Succeeded", true, u(0b101), u(3), u(2))
	c.want("Succeeded", false, u(0b100), u(3), u(3))
	c.want("Succeeded", refusal("invalid roster"), u(0), u(3), u(0))
	c.want("Succeeded", refusal("invalid roster"), u(1), u(3), u(4))
	c.want("Succeeded", refusal("invalid roster"), u(1), u(65), u(2))
	c.want("Succeeded", refusal("ineligible acceptance"), u(0b1000), u(3), u(2))

	for _, v := range [][4]u{{0, 3, 2, 0}, {0, 3, 2, 2}, {0b001, 3, 2, 1}, {1, 64, 64, 63}, {1 << 63, 64, 2, 0}} {
		want, _ := exp.ContingentAccept(v[0], v[1], v[2], v[3])
		c.want("Accept", want, v[0], v[1], v[2], v[3])
	}
	c.want("Accept", refusal("book full"), u(0b011), u(3), u(2), u(2))
	c.want("Accept", refusal("ineligible owner"), u(0), u(3), u(2), u(3))
	c.want("Accept", refusal("ineligible owner"), u(0), u(64), u(2), u(64))
	c.want("Accept", refusal("duplicate acceptance"), u(0b10), u(3), u(2), u(1))
	c.want("Accept", refusal("invalid roster"), u(0), u(3), u(0), u(1))

	for _, v := range [][7]u{ // accepted, claimed, owners, threshold, owner, price, bonus
		{0b011, 0, 3, 2, 0, 100, 7}, {0b011, 1, 3, 2, 1, 100, 7}, {0b101, 0b001, 3, 3, 2, 100, 7}, {0b100, 0, 3, 2, 2, 100, 7}, {1 << 63, 0, 64, 1, 63, 100, 7},
	} {
		mask, amount, ok := exp.ContingentClaim(true, v[0], v[1], v[2], v[3], v[4], v[5], v[6])
		if !ok {
			c.Fatal(v)
		}
		c.want("Claim", many{mask, amount}, true, v[0], v[1], v[2], v[3], v[4], v[5], v[6])
	}
	c.want("Claim", refusal("book open"), false, u(0b011), u(0), u(3), u(2), u(0), u(100), u(7))
	c.want("Claim", refusal("book open"), false, u(0b001), u(0), u(3), u(2), u(0), u(100), u(7))
	c.want("Claim", refusal("invalid claim"), true, u(0b011), u(0), u(3), u(2), u(3), u(100), u(7))
	c.want("Claim", refusal("invalid claim"), true, u(0b011), u(0b100), u(3), u(2), u(0), u(100), u(7))
	c.want("Claim", refusal("absent or paid"), true, u(0b011), u(0), u(3), u(2), u(2), u(100), u(7))
	c.want("Claim", refusal("absent or paid"), true, u(0b011), u(0b001), u(3), u(2), u(0), u(100), u(7))
	c.want("Claim", refusal("too many acceptances"), true, u(0b111), u(0), u(3), u(2), u(0), u(100), u(7))

	for _, v := range [][3]u{{10, 3, 6}, {10, 3, 7}, {10, 3, 8}, {5, 5, 0}, {5, 6, 0}, {6, 5, 0}, {top, 0, top - 1}, {top, 0, top}} {
		c.want("Terms", exp.ContingentTerms(v[0], v[1], v[2]), v[0], v[1], v[2])
	}
}

func (c *library) matching() {
	type u = uint64
	c.want("Greedy", u(3), u(3), u(9))
	c.want("Greedy", u(4), u(9), u(4))
	// Odd and even capacities, both sides of the threshold, and each of the
	// three limits: the first order, the second and the rounded average.
	cases := [][3]u{{top, top, top}, {top, 0, top}, {0, top, top}, {top, top - 1, top}, {top/2 + 1, top, top}}
	for _, capacity := range []u{1, 2, 7, 10} {
		for a := range capacity + 1 {
			for b := range capacity + 1 {
				if capacity < 5 || (a+2*b)%3 == 0 || a == capacity || b == capacity {
					cases = append(cases, [3]u{a, b, capacity})
				}
			}
		}
	}
	for _, v := range cases {
		want, ok := exp.MatchFractional(v[0], v[1], v[2])
		if !ok {
			c.Fatal(v)
		}
		c.want("Fractional", want, v[0], v[1], v[2])
	}
	c.want("Fractional", refusal("invalid capacity"), u(0), u(0), u(0))
	c.want("Fractional", refusal("invalid capacity"), u(11), u(10), u(10))
	c.want("Fractional", refusal("invalid capacity"), u(10), u(11), u(10))
	for _, v := range [][4]u{{8, 9, 10, 6}, {8, 9, 10, 5}, {8, 9, 10, 7}, {10, 10, 10, 7}, {1, 1, 10, 0}, {0, 0, 0, 0}, {0, 0, 0, 1}, {11, 10, 10, 8}, {10, 11, 10, 8}, {11, 10, 10, 1}, {10, 11, 10, 1}} {
		c.want("Verify", exp.MatchVerify(v[0], v[1], v[2], v[3]), v[0], v[1], v[2], v[3])
	}
	for _, v := range [][3]u{{9, 5, 5}, {5, 9, 5}, {9, 7, 2}, {4, 4, 0}} {
		a, b, _ := exp.MatchResidual(v[0], v[1], v[2])
		c.want("Residual", many{a, b}, v[0], v[1], v[2])
	}
	c.want("Residual", refusal("excess fill"), u(9), u(5), u(6))
	c.want("Residual", refusal("excess fill"), u(5), u(9), u(6))
}

func (c *library) netting() {
	type u = uint64
	for i := range 8 { // the smallest debt at each place
		v := []any{u(20), u(21), u(22), u(23), u(24), u(25), u(26), u(27)}
		v[i] = u(3)
		if i < 3 {
			c.want("Cycle3", u(3), v[:3]...)
		}
		if i < 4 {
			c.want("Cycle4", u(3), v[:4]...)
		}
		c.want("Cycle8", u(3), v...)
	}
	encode := func(v []uint64) (b []byte) {
		for _, x := range v {
			b = binary.BigEndian.AppendUint64(b, x)
		}
		return b
	}
	for _, n := range []int{3, 4, 8} {
		parties := []byte{0, 255, 7, 8, 128, 1, 254, 9}[:n]
		values := []uint64{500, top, 420, 77, 90, 1 << 40, 66, 501}[:n]
		for i := range n {
			debts := slices.Clone(values)
			debts[i] = 5
			_, residuals, ok := exp.NettingSettle(parties, encode(debts))
			if !ok {
				c.Fatal(debts)
			}
			c.want("Settle", residuals, parties, encode(debts))
			c.want("Verify", true, parties, encode(debts), residuals)
			wrong := bytes.Clone(residuals)
			wrong[8*i+7] ^= 1
			c.want("Verify", false, parties, encode(debts), wrong)
			debts[i] = 0
			c.want("Settle", refusal("empty obligation"), parties, encode(debts))
			c.want("Verify", refusal("empty obligation"), parties, encode(debts), encode(debts))
			twice := bytes.Clone(parties)
			twice[i] = twice[(i+1)%n]
			c.want("Settle", refusal("repeated participant"), twice, encode(values))
		}
		c.want("Settle", refusal("debt count"), parties, encode(values)[:8*n-1])
		c.want("Settle", refusal("debt count"), parties, append(encode(values), 0))
		c.want("Verify", false, parties, encode(values), encode(values)[:8*n-8])
	}
	for _, n := range []int{0, 1, 2, 5, 6, 7, 9, 16} {
		parties, debts := make([]byte, n), make([]uint64, n)
		for i := range n {
			parties[i], debts[i] = byte(i), u(i+1)
		}
		c.want("Settle", refusal("cycle size"), parties, encode(debts))
	}
}

func (c *library) quota() {
	type u = uint64
	cases := [][4]u{ // supporters, voters, seats, size
		{34, 100, 2, 1}, {33, 100, 2, 1}, {67, 100, 2, 2}, {66, 99, 2, 2}, {67, 99, 2, 2}, {3, 5, 2, 2}, {5, 3, 1, 1}, {0, 0, 1, 1}, {1, 0, 1, 1},
		{3, 3, 0, 0}, {3, 3, 0, 1}, {3, 3, 2, 0}, {3, 3, 1, 2}, {3, 3, 64, 1}, {3, 3, 64, 64}, {3, 3, 65, 1}, {top, top, top, 1},
		{top, top, 64, 64}, {top, top, 1, 3}, {top / 65, top, 64, 1}, {top/65 + 1, top, 64, 1}, {top / 2, top, 1, 1}, {top/2 + 1, top, 1, 1}, {top, top - 1, 1, 1},
	}
	for _, v := range cases {
		c.want("Droop", exp.QuotaDroop(v[0], v[1], v[2], v[3]), v[0], v[1], v[2], v[3])
	}
	// Pairs of masks with the same number of bits and with one more.
	type pair struct{ more, less u }
	pairs := []pair{{1, 0}, {3, 1 << 63}, {top, top - 1}, {top, top >> 1}, {0xff, 0x7f << 56}, {0x5555555555555555, 0xaaaaaaaaaaaaaaa8}, {0xaaaaaaaaaaaaaaaa, 0x5555555555555554},
		{0xcccccccccccccccc, 0x3333333333333331}, {0x3333333333333333, 0xcccccccccccccc4c}, {0xf0f0f0f0f0f0f0f0, 0x0f0f0f0f0f0f0f07}, {0x0f0f0f0f0f0f0f0f, 0xf0f0f0f0f0f0f070}}
	for _, n := range []int{8, 16, 17, 31, 33, 50, 63} {
		pairs = append(pairs, pair{c.mask(n), c.mask(n - 1)})
	}
	for _, p := range pairs {
		c.want("Supports", true, top, p.less, p.more)
		c.want("Supports", false, top, p.more, p.less)
		c.want("Supports", false, top, p.more, bits.Reverse64(p.more))
	}
	c.want("Supports", false, u(0b0011), u(0b0001), u(0b1101)) // one each of what the voter approves
	c.want("Supports", true, u(0b1100), u(0b0111), u(0b1100))

	for _, v := range [][6]u{ // seen, eligible, voter, ballot, winners, proposal
		{0, 7, 0, 0b110, 1, 6}, {1, 7, 1, 0b110, 1, 6}, {3, 7, 2, 0b110, 1, 6}, {1, top, 63, 0b110, 1, 6},
	} {
		want, ok := exp.QuotaAddSupport(v[0], v[1], v[2], v[3], v[4], v[5])
		if !ok {
			c.Fatal(v)
		}
		c.want("AddSupport", want, v[0], v[1], v[2], v[3], v[4], v[5])
	}
	c.want("AddSupport", refusal("invalid voter"), u(0), top, u(64), u(6), u(1), u(6))
	c.want("AddSupport", refusal("ineligible voter"), u(0b1000), u(7), u(0), u(6), u(1), u(6))
	c.want("AddSupport", refusal("ineligible voter"), u(0), u(7), u(3), u(6), u(1), u(6))
	c.want("AddSupport", refusal("duplicate voter"), u(0b100), u(7), u(2), u(6), u(1), u(6))
	c.want("AddSupport", refusal("no improvement"), u(0), u(7), u(2), u(3), u(1), u(6))
	c.want("AddSupport", refusal("no improvement"), u(0), u(7), u(2), u(1), u(1), u(6))

	for _, v := range [][4]u{ // seen, eligible, winners, proposal
		{0b011, 0b111, 0b011, 0b100}, {0b001, 0b111, 0b011, 0b100}, {0b011, 0b111, 0b011, 0b1100}, {0b111, 0b111, 0b011, 0b1100},
		{0b111, 0b111, 0b011, 0b001}, {0b111, 0b111, 0b011, 0b011}, {0b111, 0b111, 0b011, 0b101}, {0b1011, 0b0111, 0b011, 0b100},
		{0b111, 0b111, 0, 0b100}, {0b111, 0b111, 0b1, 0}, {0, 0, 0b1, 0b10}, {0b11, 0b11, 0b1, 0b110}, {top, top, top >> 1, 1 << 63}, {top >> 1, top, 1, 1 << 63}, {top >> 32, top, 1, 1 << 63}, {top >> 31, top, 1, 1 << 63},
	} {
		c.want("Blocks", exp.QuotaBlocks(v[0], v[1], v[2], v[3]), v[0], v[1], v[2], v[3])
	}
}

func (c *library) reserves() {
	type u = uint64
	for _, v := range [][3]u{{100, 1, 3}, {100, 3, 3}, {2, 1, 3}, {0, 1, 1}, {top, top - 1, top}, {top, 2, 3}} {
		want, _ := exp.ReserveActive(v[0], v[1], v[2])
		c.want("Active", want, v[0], v[1], v[2])
	}
	for _, v := range [][3]u{{100, 0, 3}, {100, 4, 3}, {100, 0, 0}, {0, 1, 0}} {
		c.want("Active", refusal("invalid fraction"), v[0], v[1], v[2])
	}
	for _, v := range [][8]u{ // x, y, a, b, last, round, num, den
		{100, 200, 30, 40, 5, 6, 1, 3}, {100, 200, 30, 40, 6, 6, 1, 3}, {100, 200, 0, 0, 0, 1, 2, 3}, {100, 200, 100, 200, 4, 9, 3, 3}, {100, 200, 100, 200, 9, 9, 3, 3},
	} {
		a, b, ok := exp.ReserveOpen(v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7])
		if !ok {
			c.Fatal(v)
		}
		c.want("Open", many{a, b}, v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7])
	}
	for _, v := range []struct {
		why refusal
		in  [8]u
	}{
		{"invalid round", [8]u{100, 200, 30, 40, 0, 0, 1, 3}}, {"invalid round", [8]u{100, 200, 30, 40, 7, 6, 1, 3}},
		{"active exceeds total", [8]u{100, 200, 101, 40, 5, 6, 1, 3}}, {"active exceeds total", [8]u{100, 200, 30, 201, 5, 6, 1, 3}},
		{"active exceeds total", [8]u{100, 200, 101, 40, 6, 6, 1, 3}}, {"active exceeds total", [8]u{100, 200, 30, 201, 6, 6, 1, 3}},
		{"invalid fraction", [8]u{100, 200, 30, 40, 6, 6, 0, 3}}, {"invalid fraction", [8]u{100, 200, 30, 40, 6, 6, 4, 3}},
		{"invalid fraction", [8]u{100, 200, 30, 40, 5, 6, 0, 3}}, {"invalid fraction", [8]u{100, 200, 30, 40, 5, 6, 4, 3}},
	} {
		c.want("Open", v.why, v.in[0], v.in[1], v.in[2], v.in[3], v.in[4], v.in[5], v.in[6], v.in[7])
	}
	for _, v := range [][3]u{{100, 200, 10}, {100, 200, 100}, {1000, 2, 1}, {1, top, 1}, {top - 2, top, 1}, {3, 1000, top - 4}, {250, 500, 249}, {99, 100, 100}} {
		want, ok := exp.ReserveQuote(v[0], v[1], v[2])
		if !ok {
			c.Fatal(v)
		}
		c.want("Quote", want, v[0], v[1], v[2])
	}
	for _, v := range [][3]u{{0, 200, 10}, {100, 0, 10}, {100, 200, 0}} {
		c.want("Quote", refusal("empty trade"), v[0], v[1], v[2])
	}
	c.want("Quote", overflow, top-3, u(5), u(3))
	c.want("Quote", overflow, top-1, u(5), u(5))
	c.want("Quote", overflow, top, u(5), u(2))
	for _, v := range [][6]u{ // x, y, a, b, amount, least
		{1000, 2000, 300, 600, 30, 1}, {1000, 2000, 300, 600, 30, 54}, {1000, 2000, 1000, 2000, 100, 0},
		{1858, 1100, 358, 350, 142, 99}, // back in the same round, where the pool as a whole pays 78
		{2, 100, 1, 90, 1, 30},          // the curve of the rounded balances pays 45 and takes from the pool
		{5, 9, 2, 4, 2, 0}, {1000, 1999, 333, 666, 100, 0}, {4, 3, 1, 1, 9, 0}, {10, 11, 3, 4, 1, 0},
	} {
		x, y, a, b, out, ok := exp.ReserveSwap(v[0], v[1], v[2], v[3], v[4], v[5])
		if !ok {
			c.want("Swap", refusal("slippage"), v[0], v[1], v[2], v[3], v[4], v[5])
			continue
		}
		c.want("Swap", many{x, y, a, b, out}, v[0], v[1], v[2], v[3], v[4], v[5])
	}
	for range 20 {
		v := [5]u{1 + c.noise.Uint64N(40), 1 + c.noise.Uint64N(400), 0, 0, 1 + c.noise.Uint64N(20)}
		v[2], v[3] = 1+c.noise.Uint64N(v[0]), 1+c.noise.Uint64N(v[1])
		if x, y, a, b, out, ok := exp.ReserveSwap(v[0], v[1], v[2], v[3], v[4], 0); ok {
			c.want("Swap", many{x, y, a, b, out}, v[0], v[1], v[2], v[3], v[4], u(0))
		}
	}
	c.want("Swap", refusal("active exceeds total"), u(1000), u(2000), u(1001), u(600), u(30), u(1))
	c.want("Swap", refusal("active exceeds total"), u(1000), u(2000), u(300), u(2001), u(30), u(1))
	c.want("Swap", refusal("slippage"), u(1000), u(2000), u(300), u(600), u(30), u(55))
	c.want("Swap", refusal("slippage"), u(1000), u(2), u(300), u(1), u(1), u(0))
}

func (c *library) rewards() {
	type u = uint64
	for _, v := range [][2]u{
		{0, 9}, {999, 1000}, {971, 1000}, {1000, 1000}, {5000, 1000}, {top - 1, top}, {top / 100 * 97, top}, {1, top},
		{541693, 661413}, // another order of the products of Power22 gives one more
	} {
		for exponent, name := range map[uint64]string{2: "Power2", 4: "Power4", 8: "Power8", 16: "Power16", 22: "Power22", 32: "Power32"} {
			want, ok := exp.RewardPower(v[0], v[1], exponent)
			if !ok {
				c.Fatal(v)
			}
			c.want(name, want, v[0], v[1])
		}
	}
	for _, name := range []string{"Power2", "Power4", "Power8", "Power16", "Power22", "Power32"} {
		c.want(name, refusal("empty target"), u(5), u(0))
	}
	const scale = exp.RewardScale
	for _, v := range [][5]u{ // budget, weight, members, contribution, total
		{1001, scale / 2, 3, 5, 9}, {1001, 0, 3, 5, 9}, {1001, scale, 3, 5, 9}, {1001, scale / 3, 3, 0, 0}, {1001, scale / 3, 3, 9, 9}, {top, scale / 3, 7, top - 1, top}, {10, 1, 3, 0, 9},
	} {
		want, ok := exp.RewardBlend(v[0], v[1], v[2], v[3], v[4])
		if !ok {
			c.Fatal(v)
		}
		c.want("Blend", want, v[0], v[1], v[2], v[3], v[4])
	}
	c.want("Blend", refusal("invalid snapshot"), u(10), scale+1, u(3), u(5), u(9))
	c.want("Blend", refusal("invalid snapshot"), u(10), scale/2, u(0), u(5), u(9))
	c.want("Blend", refusal("invalid snapshot"), u(10), scale/2, u(3), u(10), u(9))
	c.want("Blend", refusal("invalid snapshot"), u(10), scale/2, u(3), u(1), u(0))
	for _, v := range [][6]u{{97, 100, 100003, 3, 5, 9}, {200, 100, 100003, 3, 5, 9}, {0, 100, 100003, 3, 5, 9}, {97, 100, 100003, 3, 0, 0}} {
		want, ok := exp.RewardShare(v[0], v[1], v[2], v[3], v[4], v[5])
		if !ok {
			c.Fatal(v)
		}
		c.want("Share", want, v[0], v[1], v[2], v[3], v[4], v[5])
	}
	c.want("Share", refusal("empty target"), u(1), u(0), u(10), u(3), u(5), u(9))
	c.want("Share", refusal("invalid snapshot"), u(1), u(2), u(10), u(0), u(5), u(9))

	points := []u{4, 0, 7, 2}
	for _, weight := range []u{0, scale / 3, scale} {
		for _, total := range []u{0, 13} {
			var before, paid u
			for i, p := range points {
				if total == 0 {
					p = 0
				}
				want, ok := exp.RewardAllocation(1003, weight, 4, u(i), before, p, total)
				if !ok {
					c.Fatal(weight, total, i)
				}
				c.want("Allocation", want, u(1003), weight, u(4), u(i), before, p, total)
				before += p
				paid += want
			}
			if paid != 1003 {
				c.Fatal("the reference leaves dust", paid)
			}
		}
	}
	big, _ := exp.RewardAllocation(top, scale/3, 3, 0, top-2, 1, top)
	c.want("Allocation", big, top, scale/3, u(3), u(0), top-2, u(1), top)
	for _, v := range [][7]u{ // budget, weight, members, index, before, points, total
		{10, scale + 1, 4, 0, 0, 4, 13}, {1003, 0, 4, 4, 0, 4, 13}, {1003, 0, 0, 0, 0, 4, 13}, {1003, 0, 4, 0, 14, 0, 13}, {1003, 0, 4, 0, 5, 9, 13}, {1003, 0, 4, 0, 0, 1, 0},
	} {
		c.want("Allocation", refusal("invalid position"), v[0], v[1], v[2], v[3], v[4], v[5], v[6])
	}
}

// plan has the fifteen numbers of fairshare in their order.
type plan [15]uint64

func (p plan) encode() (b []byte) {
	for _, v := range p {
		b = binary.BigEndian.AppendUint64(b, v)
	}
	return b
}

func (p plan) reference() exp.FairSharePlan {
	return exp.FairSharePlan{Contributions: [3]uint64(p[:3]), Spending: [3]uint64(p[3:6]), Values: [3][3]uint64{[3]uint64(p[6:9]), [3]uint64(p[9:12]), [3]uint64(p[12:])}}
}

// score gives the three terms of the score of a project, times all utilities,
// and the limit.
func (p plan) score(project int) (terms [3]uint64, limit uint64) {
	var u [3]uint64
	limit = 1
	for i := range u {
		for j := range 3 {
			u[i] += p[6+3*i+j] * p[3+j]
		}
		limit *= u[i]
	}
	for i := range terms {
		if u[i] > 0 {
			terms[i] = p[i] * p[6+3*i+project] * (limit / u[i])
		}
	}
	return terms, limit
}

func (c *library) fairshare() {
	c.fairshareVerify()
	c.fairshareSnapshot()
}

func (c *library) fairshareVerify() {
	random := func(limit uint64) (p plan) {
		for i := range 3 {
			p[i] = 1 + c.noise.Uint64N(limit)
		}
		budget := p[0] + p[1] + p[2]
		p[3] = c.noise.Uint64N(budget + 1)
		p[4] = c.noise.Uint64N(budget - p[3] + 1)
		p[5] = budget - p[3] - p[4]
		for i := 6; i < 15; i++ {
			p[i] = c.noise.Uint64N(11)
		}
		return p
	}
	verify := func(p plan) {
		c.Helper()
		c.want("Verify", p.reference().Fair(), p.encode())
	}
	valid := func(p plan) bool { _, ok := p.reference().Encode(); return ok }
	// A project alone is over the limit, by less than any of its three terms.
	// So each term counts, in its own place.
	for project := range 3 {
		for found := 0; found < 4; {
			p := random(9)
			if !valid(p) {
				continue
			}
			only := true
			for j := range 3 {
				terms, limit := p.score(j)
				sum := terms[0] + terms[1] + terms[2]
				if j == project {
					only = only && sum > limit && sum-limit < slices.Min(terms[:])
				} else {
					only = only && sum <= limit
				}
			}
			if only {
				verify(p)
				found++
			}
		}
	}
	// Fair plans, where each funded project is exactly at the limit. All
	// values differ from their neighbors, so no two can change places.
	for found := 0; found < 6; {
		p := random(6)
		p[4] = c.noise.Uint64N(p[4] + 1)
		p[5] = p[0] + p[1] + p[2] - p[3] - p[4]
		if valid(p) && p[3] > 0 && p[4] > 0 && p[5] > 0 && p.reference().Fair() {
			verify(p)
			found++
		}
	}
	for range 10 {
		if p := random(3000); valid(p) {
			verify(p)
		}
	}
	good := plan{3, 2, 1, 2, 1, 3, 0, 0, 10, 2, 0, 0, 0, 1, 0} // CL15, fair
	if !good.reference().Fair() {
		c.Fatal("the example is not fair")
	}
	verify(good)
	// The largest budget and values. Nothing overflows.
	verify(plan{9998, 1, 1, 10000, 0, 0, 10, 10, 10, 10, 10, 10, 10, 10, 10})
	verify(plan{3334, 3333, 3333, 3334, 3333, 3333, 10, 0, 0, 0, 10, 0, 0, 0, 10})

	c.want("Verify", refusal("plan size"), good.encode()[:119])
	c.want("Verify", refusal("plan size"), append(good.encode(), 0))
	c.want("Verify", refusal("plan size"), []byte{})
	refuse := func(why refusal, p plan) {
		c.Helper()
		c.want("Verify", why, p.encode())
	}
	flat := func(p plan) plan { // everybody values everything alike
		for i := 6; i < 15; i++ {
			p[i] = 1
		}
		return p
	}
	for i := range 3 {
		p := flat(plan{3, 3, 3, 2, 2, 2})
		p[i] = 0
		refuse("contributions", p)
		p[i] = 10001
		refuse("contributions", p)
		// A share above the budget, even if the sum would be one again.
		p = flat(plan{3, 3, 3, 0, 0, 0})
		p[3+i], p[3+(i+1)%3] = top, 9
		refuse("spending", p)
	}
	refuse("spending", flat(plan{3, 3, 3, 3, 3, 4}))
	refuse("spending", flat(plan{3, 3, 3, 3, 3, 2}))
	refuse("spending", flat(plan{5000, 5000, 1, 10001, 0, 0}))
	for i := 6; i < 15; i++ {
		p := flat(plan{3, 3, 3, 3, 3, 3})
		p[i] = 10
		verify(p)
		p[i] = 11
		refuse("values", p)
	}
	for donor := range 3 { // the donor values only what gets nothing
		p := flat(plan{3, 3, 3, 9, 0, 0})
		p[6+3*donor] = 0
		refuse("zero utility", p)
		p[7+3*donor], p[8+3*donor] = 0, 0
		refuse("zero utility", p)
	}
}

func (c *library) fairshareSnapshot() {
	plan := plan{3, 2, 1, 2, 1, 3, 0, 0, 10, 2, 0, 0, 0, 1, 0}
	var donors, projects [3][32]byte
	var d, p []byte
	for i := range 3 {
		donors[i], projects[i] = [32]byte{byte(1 + i), 31: byte(17 + i)}, [32]byte{byte(4 + i), 31: byte(33 + i)}
		d, p = append(d, donors[i][:]...), append(p, projects[i][:]...)
	}
	sp, err := c.Node.Algod.SuggestedParams().Do(c.Context())
	if err != nil {
		c.Fatal(err)
	}
	for _, rounds := range [][2]uint64{{1, 11}, {1 << 40, 1<<40 + 99}, {100, 110}} {
		want, ok := plan.reference().Snapshot([32]byte(sp.GenesisHash), c.ID, rounds[0], rounds[1], donors, projects)
		if !ok {
			c.Fatal(rounds)
		}
		c.want("Snapshot", want[:], d, p, plan.encode(), rounds[0], rounds[1])
	}
	// A byte that moves to the next field would keep the hashed text.
	text := plan.encode()
	c.want("Snapshot", refusal("field length"), d[:95], append([]byte{d[95]}, p...), text, uint64(1), uint64(11))
	c.want("Snapshot", refusal("field length"), append(bytes.Clone(d), p[0]), p[1:], text, uint64(1), uint64(11))
	c.want("Snapshot", refusal("field length"), d, p[:95], text, uint64(1), uint64(11))
	c.want("Snapshot", refusal("field length"), d[:95], p, text, uint64(1), uint64(11))
	c.want("Snapshot", refusal("field length"), d, p, text[:119], uint64(1), uint64(11))
	c.want("Snapshot", refusal("field length"), d, p, append(text, 0), uint64(1), uint64(11))
	for _, rounds := range [][2]uint64{{0, 20}, {100, 109}, {100, 100}, {100, 99}} {
		c.want("Snapshot", refusal("settlement window"), d, p, text, rounds[0], rounds[1])
	}
}
