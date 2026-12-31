package exp

import (
	"math"
	"math/big"
)

// ReserveActive returns floor(total*num/den) and a valid-fraction flag.
func ReserveActive(total, num, den uint64) (uint64, bool) {
	if den == 0 || num == 0 || num > den {
		return 0, false
	}
	product := new(big.Int).Mul(new(big.Int).SetUint64(total), new(big.Int).SetUint64(num))
	return product.Quo(product, new(big.Int).SetUint64(den)).Uint64(), true
}

// ReserveOpen returns both active balances for the requested round.
func ReserveOpen(x, y, a, b, last, round, num, den uint64) (uint64, uint64, bool) {
	if a > x || b > y || round == 0 || round < last || num == 0 || num > den {
		return 0, 0, false
	}
	if last < round {
		a, _ = ReserveActive(x, num, den)
		b, _ = ReserveActive(y, num, den)
	}
	return a, b, true
}

// ReserveQuote computes the output as b minus the rounded-up rest on the curve
// through a+1 and b. See the package reserves for the reason of the one unit.
// The flag distinguishes a valid zero quote from invalid or overflowing input.
func ReserveQuote(a, b, amount uint64) (uint64, bool) {
	if a == 0 || b == 0 || amount == 0 || math.MaxUint64-a <= amount {
		return 0, false
	}
	product := new(big.Int).Mul(new(big.Int).SetUint64(a+1), new(big.Int).SetUint64(b))
	remaining, rem := new(big.Int).QuoRem(product, new(big.Int).SetUint64(a+1+amount), new(big.Int))
	if rem.Sign() != 0 {
		remaining.Add(remaining, big.NewInt(1))
	}
	return b - remaining.Uint64(), true
}

// ReserveSwap returns new totals, active balances, output and success.
func ReserveSwap(x, y, a, b, amount, least uint64) (uint64, uint64, uint64, uint64, uint64, bool) {
	out, ok := ReserveQuote(a, b, amount)
	if !ok || a > x || b > y || amount > math.MaxUint64-x || out == 0 || out < least {
		return 0, 0, 0, 0, 0, false
	}
	return x + amount, y - out, a + amount, b - out, out, true
}
