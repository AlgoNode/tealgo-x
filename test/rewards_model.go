// Package test runs the packages below x on a private node and compares them with
// models in Go.
package test

import (
	"errors"
	"maps"
	"math"
	"math/big"
	"slices"

	"github.com/algorand/go-algorand-sdk/v2/types"
)

// The texts of package rewards.
var (
	errStarted = errors.New("the pool exists")
	errPool    = errors.New("no such pool")
	errInUse   = errors.New("the pool has members or owes rewards")
	errTime    = errors.New("a stream needs a time")
	errShares  = errors.New("more shares than the member has")
	errFull    = errors.New("the shares or the unpaid rewards of the pool exceed 64 bits")
)

// income is what one pool of package rewards should do, computed in another way:
// each division credits all members at once, and nothing is taken modulo
// anything. A part is 1/2^64 of a unit.
type income struct {
	members map[types.Address]*earner
	paidIn  *big.Int // units, ever
	taken   *big.Int // units, by members and by stop, ever
	sum     *big.Int // rewards per share in parts, ever
	rest    *big.Int // parts
	held    uint64

	// The stream.
	amount, released uint64
	elapsed, span    uint64
	last             uint64

	// For the comparison with exact fractions.
	divisions int64
	most      *big.Int // highest total of shares
	forfeited *big.Int // parts that leaving members gave back
}

type earner struct {
	shares uint64
	parts  *big.Int // earned and not taken
	mark   *big.Int // sum when somebody last looked at this member
	seen   *big.Int // parts at that time

	exact *big.Int // what is fair, ever, in 1/2^256 of a unit
	got   *big.Int // parts taken or given back, ever
}

func newIncome() *income {
	return &income{members: map[types.Address]*earner{}, paidIn: new(big.Int), taken: new(big.Int), sum: new(big.Int),
		rest: new(big.Int), most: new(big.Int), forfeited: new(big.Int)}
}

func number(x uint64) *big.Int { return new(big.Int).SetUint64(x) }

// parts of a number of units.
func parts(x *big.Int) *big.Int { return new(big.Int).Lsh(x, 64) }

func (p *income) total() *big.Int {
	sum := new(big.Int)
	for _, m := range p.members {
		sum.Add(sum, number(m.shares))
	}
	return sum
}

func (p *income) unpaid() *big.Int { return new(big.Int).Sub(p.paidIn, p.taken) }

func (p *income) waiting() uint64 { return p.held + p.amount - p.released }

// until lets the time pass and divides what is due.
func (p *income) until(now uint64) {
	total := p.total()
	if total.Sign() > 0 {
		// What the stream has paid out after so many seconds is a line from zero.
		p.elapsed = min(p.elapsed+now-p.last, p.span)
		if p.amount > 0 {
			line := new(big.Int).Mul(number(p.amount), number(p.elapsed))
			reached := line.Div(line, number(p.span)).Uint64()
			p.held += reached - p.released
			p.released = reached
		}
		if p.most.Cmp(total) < 0 {
			p.most.Set(total)
		}
		p.divisions++
		due := number(p.held)
		each, rest := new(big.Int).QuoRem(new(big.Int).Add(parts(due), p.rest), total, new(big.Int))
		p.held, p.rest = 0, rest
		p.sum.Add(p.sum, each)
		for _, m := range p.members {
			shares := number(m.shares)
			m.parts.Add(m.parts, new(big.Int).Mul(each, shares))
			fair := new(big.Int).Mul(due, shares)
			m.exact.Add(m.exact, fair.Div(fair.Lsh(fair, 256), total))
		}
	}
	p.last = now
}

func (p *income) member(who types.Address) *earner {
	m := p.members[who]
	if m == nil {
		m = &earner{parts: new(big.Int), exact: new(big.Int), got: new(big.Int)}
		p.members[who] = m
	}
	return m
}

// look is the end of every action on a member.
func (p *income) look(who types.Address) {
	m := p.members[who]
	m.mark, m.seen = new(big.Int).Set(p.sum), new(big.Int).Set(m.parts)
	if m.shares == 0 && m.parts.BitLen() <= 64 {
		p.forfeited.Add(p.forfeited, m.parts)
		p.rest.Add(p.rest, m.parts)
		p.held += new(big.Int).Rsh(p.rest, 64).Uint64()
		p.rest.And(p.rest, number(math.MaxUint64))
		delete(p.members, who)
	}
}

func (p *income) add(now uint64, who types.Address, shares uint64) error {
	if new(big.Int).Add(p.total(), number(shares)).BitLen() > 64 {
		return errFull
	}
	p.until(now)
	p.member(who).shares += shares
	p.look(who)
	return nil
}

func (p *income) remove(now uint64, who types.Address, shares uint64) error {
	if m := p.members[who]; shares > 0 && (m == nil || m.shares < shares) {
		return errShares
	}
	p.until(now)
	p.member(who).shares -= shares
	p.look(who)
	return nil
}

func (p *income) claimable(who types.Address) uint64 {
	if m := p.members[who]; m != nil {
		return new(big.Int).Rsh(m.parts, 64).Uint64()
	}
	return 0
}

func (p *income) take(now uint64, who types.Address) uint64 {
	p.until(now)
	amount := p.claimable(who)
	m := p.member(who)
	m.parts.Sub(m.parts, parts(number(amount)))
	m.got.Add(m.got, parts(number(amount)))
	p.taken.Add(p.taken, number(amount))
	p.look(who)
	return amount
}

func (p *income) receive(amount uint64) error {
	if new(big.Int).Add(p.unpaid(), number(amount)).BitLen() > 64 {
		return errFull
	}
	p.paidIn.Add(p.paidIn, number(amount))
	return nil
}

func (p *income) share(now, amount uint64) error {
	if err := p.receive(amount); err != nil {
		return err
	}
	p.held += amount
	p.until(now)
	return nil
}

func (p *income) stream(now, amount, seconds uint64) error {
	if seconds == 0 {
		return errTime
	}
	if err := p.receive(amount); err != nil {
		return err
	}
	p.until(now)
	p.amount, p.released, p.elapsed, p.span = p.amount-p.released+amount, 0, 0, seconds
	return nil
}

func (p *income) stop(now uint64) uint64 {
	p.until(now)
	amount := p.waiting()
	p.taken.Add(p.taken, number(amount))
	p.held, p.amount, p.released = 0, 0, 0
	return amount
}

// end is what comes back when the pool goes. Only a member can prevent it.
func (p *income) end() (uint64, error) {
	if len(p.members) > 0 {
		return 0, errInUse
	}
	return p.waiting(), nil
}

// balanced is the invariant: what was paid in is what was taken, what members
// have earned and what is not yet divided, to the last part.
func (p *income) balanced() bool {
	sum := parts(p.taken)
	for _, m := range p.members {
		sum.Add(sum, m.parts)
	}
	sum.Add(sum, parts(number(p.waiting())))
	sum.Add(sum, p.rest)
	return sum.Cmp(parts(p.paidIn)) == 0
}

// fair tells whether no member is further from the exact fractions than all
// divisions together can round, plus what leaving members gave back.
func (p *income) fair() bool {
	limit := new(big.Int).Mul(p.most, big.NewInt(p.divisions))
	limit.Add(limit, p.forfeited).Add(limit, big.NewInt(1))
	for _, m := range p.members {
		has := new(big.Int).Add(m.parts, m.got)
		if has.Sub(has, new(big.Int).Rsh(m.exact, 192)).CmpAbs(limit) > 0 {
			return false
		}
	}
	return true
}

// known are the members in a fixed order.
func (p *income) known() []types.Address {
	return slices.SortedFunc(maps.Keys(p.members), func(a, b types.Address) int { return slices.Compare(a[:], b[:]) })
}
