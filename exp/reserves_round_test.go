package exp

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

// round is the state of a pool within one round. Turned swaps its two sides, so
// that a trade in either direction is the same call.
type round struct{ x, y, a, b uint64 }

func (r round) turned() round { return round{r.y, r.x, r.b, r.a} }

func (r round) product() *big.Int { return wide(r.x, r.y) }

func wide(a, b uint64) *big.Int {
	return new(big.Int).Mul(new(big.Int).SetUint64(a), new(big.Int).SetUint64(b))
}

// swap makes one trade and checks what holds for each. It gives false for a
// trade that is refused.
func (r round) swap(t *testing.T, least *big.Int, amount uint64) (round, uint64, bool) {
	t.Helper()
	x, y, a, b, out, ok := ReserveSwap(r.x, r.y, r.a, r.b, amount, 0)
	if !ok {
		return r, 0, false
	}
	next := round{x, y, a, b}
	if x-a != r.x-r.a || y-b != r.y-r.b || x != r.x+amount || y != r.y-out {
		t.Fatalf("%+v with %d gives %+v: the passive balances moved", r, amount, next)
	}
	// Not more than the active curve: the product of the active balances stays.
	if wide(a, b).Cmp(wide(r.a, r.b)) < 0 {
		t.Fatalf("%+v with %d gives %d, above the active curve", r, amount, out)
	}
	if next.product().Cmp(least) < 0 {
		t.Fatalf("%+v with %d gives %+v, below the product %s of the opening", r, amount, next, least)
	}
	// The way back loses less than two units and the price of two of the other side.
	_, _, _, _, back, _ := ReserveSwap(y, x, b, a, out, 0)
	price := new(big.Int).Add(wide(amount, 2), new(big.Int).SetUint64(r.a))
	if back > amount || amount-back > 2 && wide(amount-back-2, r.b+1).Cmp(price) >= 0 {
		t.Fatalf("%+v with %d gives %d and back %d", r, amount, out, back)
	}
	return next, out, true
}

// An outside audit found this trade. It paid 78, the price of the whole pool.
func TestReserveBack(t *testing.T) {
	x, y, a, b, out, ok := ReserveSwap(1000, 2000, 250, 500, 100, 0)
	if !ok || out != 142 {
		t.Fatal(out, ok)
	}
	y, x, b, a, out, ok = ReserveSwap(y, x, b, a, 142, 99)
	if !ok || out != 99 || x != 1001 || y != 2000 || a != 251 || b != 500 {
		t.Fatal(x, y, a, b, out, ok)
	}
}

// All pools of up to ten units with all fractions up to fifths, and all ways of up
// to three trades of 1 to 9 units in both directions.
func TestReserveRoundSmall(t *testing.T) {
	trades := 0
	for x := uint64(1); x <= 10; x++ {
		for y := uint64(1); y <= 10; y++ {
			for den := uint64(1); den <= 5; den++ {
				for num := uint64(1); num <= den; num++ {
					a, b, ok := ReserveOpen(x, y, 0, 0, 0, 1, num, den)
					if !ok {
						t.Fatal(x, y, num, den)
					}
					open := round{x, y, a, b}
					seen := map[round]bool{open: true}
					for now, depth := []round{open}, 0; depth < 3; depth++ {
						var next []round
						for _, r := range now {
							for amount := uint64(1); amount <= 9; amount++ {
								for _, back := range []bool{false, true} {
									from := r
									if back {
										from = r.turned()
									}
									to, _, ok := from.swap(t, open.product(), amount)
									if !ok {
										continue
									}
									if trades++; back {
										to = to.turned()
									}
									if !seen[to] {
										seen[to] = true
										next = append(next, to)
									}
								}
							}
						}
						now = next
					}
				}
			}
		}
	}
	if trades < 50_000 {
		t.Fatal("only", trades)
	}
}

// Large pools of any shape over many rounds, with trades of any size.
func TestReserveRoundLarge(t *testing.T) {
	noise := rand.New(rand.NewPCG(14, 1))
	size := func(bits int) uint64 { return 1 + noise.Uint64()>>(64-1-noise.IntN(bits)) }
	trades := 0
	for range 3000 {
		r := round{x: size(62), y: size(62)}
		den := size(62)
		num := 1 + noise.Uint64N(den)
		for at := uint64(1); at <= 4; at++ {
			var ok bool
			if r.a, r.b, ok = ReserveOpen(r.x, r.y, r.a, r.b, at-1, at, num, den); !ok {
				t.Fatal(r, num, den)
			}
			least := r.product()
			for range 12 {
				if noise.IntN(2) == 0 {
					r = r.turned()
				}
				amount := size(62)
				if noise.IntN(2) == 0 {
					amount = 1 + noise.Uint64N(max(r.a, 1))
				}
				var ok bool
				if r, _, ok = r.swap(t, least, amount); ok {
					trades++
				}
			}
		}
	}
	if trades < 50_000 {
		t.Fatal("only", trades)
	}
}
