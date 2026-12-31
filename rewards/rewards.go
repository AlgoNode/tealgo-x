// Package rewards divides income among the members of a pool by their shares,
// at once or evenly over time. It keeps the shares and the earnings, checks no
// caller and moves no asset. See README.md in this directory. Tested, not audited.
//
//tealgo:package
package rewards

// Prefix begins the names of all boxes of this package. The contract must not
// use it for boxes of its own.
const Prefix = "rewards_"

// One reward per share has 64 bits before and 64 bits behind the point and is
// kept modulo 2^128. A member earns less than 2^64 units between two visits,
// because Unpaid has to fit, so differences are right in spite of the modulo.
type rewardsPool struct {
	Shares   uint64 // of all members
	High     uint64 // rewards per share so far, whole units
	Low      uint64 // and parts of 2^64
	Rest     uint64 // what the last division left, in parts of 2^64 of a unit
	Unpaid   uint64 // paid in and not yet taken
	Held     uint64 // for the next division
	Amount   uint64 // of the stream
	Released uint64 // of Amount so far
	Elapsed  uint64 // seconds of the stream with members
	Span     uint64 // seconds of the whole stream
	Last     uint64 // time of the last change
}

type rewardsMember struct {
	Shares uint64
	High   uint64 // rewards per share of the pool at the last change
	Low    uint64
	Earned uint64 // and not yet taken
	Rest   uint64 // in parts of 2^64 of a unit
}

type rewardsKey struct {
	Pool    uint64
	Account address
}

// The letter behind the prefix keeps pools and members apart.
var rewardsPools = BoxMap[uint64, rewardsPool](Prefix + "p")
var rewardsMembers = BoxMap[rewardsKey, rewardsMember](Prefix + "m")

// Max is the highest number of shares in a pool, and of unpaid rewards.
const Max uint64 = 1<<64 - 1

// What a box adds to the minimum balance of the application, in microAlgos.
const (
	PoolBalance   uint64 = 2_500 + 400*(len(Prefix)+1+SizeOf[uint64]()+SizeOf[rewardsPool]())
	MemberBalance uint64 = 2_500 + 400*(len(Prefix)+1+SizeOf[rewardsKey]()+SizeOf[rewardsMember]())
)

var (
	ErrStarted = errors.New("the pool exists")
	ErrPool    = errors.New("no such pool")
	ErrInUse   = errors.New("the pool has members or owes rewards")
	ErrTime    = errors.New("a stream needs a time")
	ErrShares  = errors.New("more shares than the member has")
	ErrFull    = errors.New("the shares or the unpaid rewards of the pool exceed 64 bits")
)

// advance divides what is due until now. While nobody has shares, the stream
// stands still and Held waits.
func (p *rewardsPool) advance() {
	if p.Shares > 0 {
		due := p.Held
		if p.Released < p.Amount {
			p.Elapsed = min(p.Elapsed+(global.LatestTimestamp-p.Last), p.Span)
			// From the start of the stream, so the number of calls does not matter.
			released := MulDiv(p.Amount, p.Elapsed, p.Span)
			due += released - p.Released
			p.Released = released
		}
		p.Held = 0
		high, low, _, rest := DivModWide(due, p.Rest, 0, p.Shares)
		carry, sum := AddWide(p.Low, low)
		p.High = AddWrap(AddWrap(p.High, high), carry)
		p.Low = sum
		p.Rest = rest
	}
	p.Last = global.LatestTimestamp
}

// settle adds what the shares have earned since the last change.
func (m *rewardsMember) settle(p rewardsPool) {
	high := SubWrap(p.High, m.High)
	if p.Low < m.Low {
		high = SubWrap(high, 1)
	}
	units, parts := MulWide(m.Shares, SubWrap(p.Low, m.Low))
	carry, rest := AddWide(parts, m.Rest)
	m.Earned += m.Shares*high + units + carry
	m.Rest = rest
	m.High = p.High
	m.Low = p.Low
}

func load(pool uint64) rewardsPool {
	p, ok := rewardsPools[pool]
	Assert(ok, ErrPool)
	return p
}

func current(pool uint64) rewardsPool {
	p := load(pool)
	p.advance()
	return p
}

func settled(p rewardsPool, key rewardsKey) rewardsMember {
	m := rewardsMembers.GetOr(key, rewardsMember{})
	m.settle(p)
	return m
}

// save drops a member without shares and earnings. The fraction of a unit that
// is left goes back to the pool.
func save(p rewardsPool, m rewardsMember, key rewardsKey) {
	if m.Shares == 0 && m.Earned == 0 {
		carry, rest := AddWide(p.Rest, m.Rest)
		p.Held += carry
		p.Rest = rest
		delete(rewardsMembers, key)
	} else {
		rewardsMembers[key] = m
	}
	rewardsPools[key.Pool] = p
}

// receive counts an amount that the contract got for the pool.
func (p *rewardsPool) receive(amount uint64) {
	Assert(amount <= Max-p.Unpaid, ErrFull)
	p.Unpaid += amount
}

// Start makes an empty pool. All other functions but Known and Shares fail
// without it.
func Start(pool uint64) {
	Assert(!rewardsPools.Exists(pool), ErrStarted)
	rewardsPools[pool] = rewardsPool{}
}

// waiting is what no member has earned: the rest of the stream and what is held
// for the next division.
func (p rewardsPool) waiting() uint64 { return p.Held + (p.Amount - p.Released) }

// End deletes a pool that has no members and returns what nobody has earned, like
// Stop. That can be a unit of the fractions that the members left behind. The
// contract sends it where it belongs.
func End(pool uint64) uint64 {
	p := load(pool)
	amount := p.waiting()
	Assert(p.Shares == 0 && p.Unpaid == amount, ErrInUse) // the rest is earned
	delete(rewardsPools, pool)
	return amount
}

// Add gives shares to a member. They earn from now on.
func Add(pool uint64, who address, shares uint64) {
	key := rewardsKey{Pool: pool, Account: who}
	p := current(pool)
	m := settled(p, key)
	Assert(shares <= Max-p.Shares, ErrFull)
	m.Shares += shares
	p.Shares += shares
	save(p, m, key)
}

// Remove takes shares from a member, who keeps what they earned.
func Remove(pool uint64, who address, shares uint64) {
	key := rewardsKey{Pool: pool, Account: who}
	p := current(pool)
	m := settled(p, key)
	Assert(shares <= m.Shares, ErrShares)
	m.Shares -= shares
	p.Shares -= shares
	save(p, m, key)
}

// Take returns what a member has earned and sets it to zero. The contract has to
// send it to the member in the same call. For an unknown member it is zero.
func Take(pool uint64, who address) uint64 {
	key := rewardsKey{Pool: pool, Account: who}
	p := current(pool)
	m := settled(p, key)
	amount := m.Earned
	m.Earned = 0
	p.Unpaid -= amount
	save(p, m, key)
	return amount
}

// Share divides an amount among the shares of this moment. If there are none, it
// waits for the first member. The contract must have received the amount.
func Share(pool, amount uint64) {
	p := load(pool)
	p.receive(amount)
	p.Held += amount
	p.advance()
	rewardsPools[pool] = p
}

// Stream divides an amount evenly over the next seconds, together with the rest
// of a stream that still runs. The contract must have received the amount. Only
// for callers whom the members trust, since it changes the speed of that rest.
func Stream(pool, amount, seconds uint64) {
	Assert(seconds > 0, ErrTime)
	p := current(pool)
	p.receive(amount)
	p.Amount = p.Amount - p.Released + amount
	p.Released = 0
	p.Elapsed = 0
	p.Span = seconds
	rewardsPools[pool] = p
}

// Stop ends the stream and returns what nobody has earned: its rest, what waits
// for the first member, and a unit that came together from the fractions of those
// who left last. The contract sends it where it belongs.
func Stop(pool uint64) uint64 {
	p := current(pool)
	amount := p.waiting()
	p.Unpaid -= amount
	p.Held = 0
	p.Amount = 0
	p.Released = 0
	rewardsPools[pool] = p
	return amount
}

// Claimable is what Take would return now.
func Claimable(pool uint64, who address) uint64 {
	return settled(current(pool), rewardsKey{Pool: pool, Account: who}).Earned
}

// Shares of a member, zero for an unknown one.
func Shares(pool uint64, who address) uint64 {
	return rewardsMembers.GetOr(rewardsKey{Pool: pool, Account: who}, rewardsMember{}).Shares
}

// Known tells whether the member has a box: shares, earnings or both.
func Known(pool uint64, who address) bool {
	return rewardsMembers.Exists(rewardsKey{Pool: pool, Account: who})
}

// Total is the number of shares of all members.
func Total(pool uint64) uint64 { return load(pool).Shares }

// Unpaid is what the pool owes to members and to its stream. The contract has to
// keep that much of the reward asset, besides everything else that it owes.
func Unpaid(pool uint64) uint64 { return load(pool).Unpaid }
