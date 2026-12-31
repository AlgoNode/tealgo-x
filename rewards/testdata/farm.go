// Package farm pays a reward for staked units of an asset. The owner puts in the
// reward and the time over which it is paid out. The reward can be the staked
// asset itself. Both assets should have no clawback and no freeze address.
//
//tealgo:app global=3,2
package farm

import (
	"tealgo.dev/x/rewards"
	"tealgo/access"
	"tealgo/guard"
	"tealgo/send"
)

const pool = 0 // the only one of this contract

var (
	staked = Global[uint64]("staked_asset")
	reward = Global[uint64]("reward_asset")
)

//tealgo:create
func Create(stakedAsset, rewardAsset uint64) {
	access.Start(txn.Sender)
	staked = stakedAsset
	reward = rewardAsset
}

// Setup opts in to the assets and starts the pool. The account of the farm needs
// its minimum balance before.
//
//tealgo:method
func Setup() {
	access.OnlyOwner()
	rewards.Start(pool)
	send.Asset(staked, app.Address, 0, 0) // the same as asa.OptIn, with the code of the other transfers
	if reward != staked {
		send.Asset(reward, app.Address, 0, 0)
	}
}

// Fund pays the amount out over the next seconds, together with what is left of
// earlier ones.
//
//tealgo:method
func Fund(tokens axfer, seconds uint64) {
	access.OnlyOwner()
	guard.AssetTransfer(tokens, txn.Sender, app.Address, reward, tokens.AssetAmount)
	rewards.Stream(pool, tokens.AssetAmount, seconds)
}

// Stake needs a deposit for the box of a new member, otherwise a payment of zero.
//
//tealgo:method
func Stake(deposit pay, tokens axfer) {
	due := rewards.MemberBalance
	if rewards.Known(pool, txn.Sender) {
		due = 0
	}
	Assert(deposit.Amount == due, "wrong deposit")
	Assert(tokens.AssetAmount > 0, "nothing staked")
	guard.Payment(deposit, txn.Sender, app.Address, due)
	guard.AssetTransfer(tokens, txn.Sender, app.Address, staked, tokens.AssetAmount)
	rewards.Add(pool, txn.Sender, tokens.AssetAmount)
}

// Unstake sends no reward, so a reward asset that cannot be sent holds nobody
// back. Call Claim for it.
//
//tealgo:method
func Unstake(amount uint64) {
	known := rewards.Known(pool, txn.Sender)
	rewards.Remove(pool, txn.Sender, amount)
	send.Asset(staked, txn.Sender, amount, 0)
	refund(known)
}

//tealgo:method
//tealgo:allow open-change "each caller gets only what it has earned"
func Claim() uint64 {
	known := rewards.Known(pool, txn.Sender)
	amount := rewards.Take(pool, txn.Sender)
	send.Asset(reward, txn.Sender, amount, 0)
	refund(known)
	return amount
}

// refund returns the deposit once the box is gone.
func refund(known bool) {
	if known && !rewards.Known(pool, txn.Sender) {
		send.Payment(txn.Sender, rewards.MemberBalance, 0)
	}
}

//tealgo:readonly
func Claimable(who address) uint64 { return rewards.Claimable(pool, who) }

//tealgo:readonly
func Staked(who address) uint64 { return rewards.Shares(pool, who) }

// Stop ends the payout. The owner gets back what no member has earned.
//
//tealgo:method
func Stop() uint64 {
	access.OnlyOwner()
	amount := rewards.Stop(pool)
	send.Asset(reward, txn.Sender, amount, 0)
	return amount
}

// Close deletes the farm once all members have left and claimed. The owner gets
// all that is left, and so also what End returns.
//
//tealgo:bare call DeleteApplication
func Close() {
	access.OnlyOwner()
	_ = rewards.End(pool)
	out(staked)
	if reward != staked {
		out(reward)
	}
	itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: 0, CloseRemainderTo: txn.Sender, Fee: 0})
}

func out(id uint64) {
	itxn.Submit(itxn.AssetTransfer{Asset: id, Receiver: txn.Sender, Amount: 0, AssetCloseTo: txn.Sender, Fee: 0})
}

//tealgo:clear
func Clear() bool { return true }
