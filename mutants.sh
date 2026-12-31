#!/usr/bin/env bash
# Usage: TEALGO_ALGOD=/some/dir/algod ./mutants.sh [package ...]
# Break one function of the curated packages at a time, and of their complete
# examples, of all of them without an argument. The tests in test must notice
# each copy with a wrong result. Every condition of an Assert is taken out once.
# STDLIB_JOBS copies run at a time, 3 by default. A copy that no test can notice
# is not in the list: a comment here says which change that is, and why.
set -euo pipefail
export TEALGO_FALLBACK=refuse
cd "$(dirname "$0")"
: "${TEALGO_ALGOD:?name an algod program}"
export GOWORK=off GOAVM_ROOT=$PWD
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/x.XXXXXXXX")
export out
trap 'rm -rf -- "$out"' EXIT
go -C test test -c -o "$out/check" .

# The name of a package or of an example, its file and its tests.
declare -A file=([rewards]=rewards/rewards.go [farm]=rewards/testdata/farm.go
  [beacon]=beacon/beacon.go [raffle]=beacon/testdata/raffle.go
  [upgrade]=upgrade/upgrade.go [vault]=upgrade/testdata/vault.go
  [limited]=upgrade/testdata/limited.go
  [ratelimit]=ratelimit/ratelimit.go [bank]=ratelimit/testdata/bank.go
  [claims]=claims/claims.go [airdrop]=claims/testdata/airdrop.go
  [together]=claims/testdata/together.go
  [auction]=examples/auction.go [royalty]=examples/royalty.go)
declare -A tests=([rewards]='^TestRewards(Random|Edges|Order|Sniper|Keys)$' [farm]='^TestRewardsFarm'
  [beacon]='^TestBeacon(Pick)?$' [raffle]='^TestBeaconRaffle$'
  [upgrade]='^TestUpgrade(Times|Digest)$' [vault]='^TestUpgradeVault$' [limited]='^TestUpgradeLimited$'
  [ratelimit]='^TestRatelimit$' [bank]='^TestRatelimitBank$'
  [claims]='^TestClaims(Free)?$' [airdrop]='^TestClaimsAirdrop' [together]='^TestClaimsTogether$'
  [auction]='^TestExampleAuction$' [royalty]='^TestExampleRoyalty')
packages=(rewards farm beacon raffle upgrade vault limited ratelimit bank claims airdrop together auction royalty)
tree=(go.mod rewards beacon upgrade ratelimit claims examples)
place() { echo "${file[$1]}"; }
# shellcheck source=broken.sh
source ./broken.sh
for package in "${packages[@]}"; do
  label=$package.none
  add "$package" "$(<"$(place "$package")")" # control, the unchanged file
  echo "${tests[$package]}" >"$out/$package.tests"
done
# package.Function, conditions. Each one is always true in one copy.
without() {
  local name=$1 condition
  shift
  for condition; do broken "$name" "$condition" true; done
}

# The accumulator. p.Amount > 0 in place of p.Released < p.Amount gives the same
# results, since nothing is due after the end of a stream. It only costs more.
# high+carry in place of the inner AddWrap cannot overflow: with 2^64-1 due units
# all that is unpaid is due, so there is no rest and no carry.
advance='(p *rewardsPool) advance'
broken rewards.advance 'p.Shares > 0' 'p.Shares > 1' "$advance"
broken rewards.advance 'p.Shares > 0' 'true' "$advance"
broken rewards.advance 'due := p.Held' 'due := uint64(0)' "$advance"
broken rewards.advance 'p.Released < p.Amount' 'p.Released+1 < p.Amount' "$advance"
broken rewards.advance 'min(p.Elapsed+(global.LatestTimestamp-p.Last), p.Span)' 'p.Elapsed + (global.LatestTimestamp - p.Last)' "$advance"
broken rewards.advance 'min(p.Elapsed+(global.LatestTimestamp-p.Last), p.Span)' 'min(global.LatestTimestamp-p.Last, p.Span)' "$advance"
broken rewards.advance 'MulDiv(p.Amount, p.Elapsed, p.Span)' 'p.Amount / p.Span * p.Elapsed' "$advance"
broken rewards.advance 'MulDiv(p.Amount, p.Elapsed, p.Span)' 'p.Amount * p.Elapsed / p.Span' "$advance"
broken rewards.advance 'due += released - p.Released' 'due += released' "$advance"
broken rewards.advance 'p.Released = released' 'p.Released = p.Released' "$advance"
broken rewards.advance 'p.Held = 0' 'p.Held = p.Held' "$advance"
broken rewards.advance 'DivModWide(due, p.Rest, 0, p.Shares)' 'DivModWide(due, 0, 0, p.Shares)' "$advance"
broken rewards.advance 'p.High = AddWrap(AddWrap(p.High, high), carry)' 'p.High = p.High + high + carry' "$advance"
broken rewards.advance 'AddWrap(AddWrap(p.High, high), carry)' 'AddWrap(p.High, high) + 0*carry' "$advance"
broken rewards.advance 'p.Low = sum' 'p.Low = low + 0*sum' "$advance"
broken rewards.advance 'p.Rest = rest' 'p.Rest = 0 * rest' "$advance"
broken rewards.advance 'p.Last = global.LatestTimestamp' 'p.Last = p.Last' "$advance"
broken rewards.advance $'\t}\n\tp.Last = global.LatestTimestamp' $'\t\tp.Last = global.LatestTimestamp\n\t}' "$advance"

settle='(m *rewardsMember) settle'
broken rewards.settle 'p.Low < m.Low' 'false' "$settle"
broken rewards.settle 'p.Low < m.Low' 'p.Low <= m.Low' "$settle"
broken rewards.settle 'high := SubWrap(p.High, m.High)' 'high := p.High - m.High' "$settle"
broken rewards.settle 'SubWrap(p.Low, m.Low)' 'p.Low' "$settle"
broken rewards.settle 'AddWide(parts, m.Rest)' 'AddWide(parts, 0)' "$settle"
broken rewards.settle 'm.Earned += m.Shares*high' 'm.Earned = m.Shares*high' "$settle"
broken rewards.settle 'm.Shares*high' '0*high' "$settle"
broken rewards.settle '+ units' '+ 0*units' "$settle"
broken rewards.settle '+ carry' '+ 0*carry' "$settle"
broken rewards.settle 'm.Rest = rest' 'm.Rest = 0 * rest' "$settle"
broken rewards.settle 'm.High = p.High' 'm.High = m.High' "$settle"
broken rewards.settle 'm.Low = p.Low' 'm.Low = m.Low' "$settle"

broken rewards.load 'Assert(ok' 'Assert(ok || true'
broken rewards.current 'p.advance()' ''
broken rewards.settled 'm.settle(p)' 'm.High = p.High'
broken rewards.save 'm.Shares == 0 && ' ''
broken rewards.save ' && m.Earned == 0' ''
broken rewards.save 'm.Shares == 0 && m.Earned == 0' 'false'
broken rewards.save 'p.Held += carry' 'p.Held += 0 * carry'
broken rewards.save 'p.Rest = rest' 'p.Rest = p.Rest + 0*rest'
broken rewards.save 'delete(rewardsMembers, key)' ''
broken rewards.save 'rewardsMembers[key] = m' ''
broken rewards.save 'rewardsPools[key.Pool] = p' ''
receive='(p *rewardsPool) receive'
broken rewards.receive 'amount <= Max-p.Unpaid' true "$receive"
broken rewards.receive 'amount <= Max-p.Unpaid' 'amount < Max-p.Unpaid' "$receive"
broken rewards.receive 'p.Unpaid += amount' 'p.Unpaid = amount' "$receive"

without rewards.Start '!rewardsPools.Exists(pool)'
broken rewards.waiting 'p.Held + (p.Amount - p.Released)' 'p.Held + p.Amount - p.Released' '(p rewardsPool) waiting'
broken rewards.waiting 'p.Held + (p.Amount - p.Released)' 'p.Amount - p.Released' '(p rewardsPool) waiting'
broken rewards.waiting 'p.Held + (p.Amount - p.Released)' 'p.Held + p.Amount' '(p rewardsPool) waiting'
without rewards.End 'p.Shares == 0' 'p.Unpaid == amount'
broken rewards.End 'p.Unpaid == amount' 'p.Unpaid == 0'
broken rewards.End 'return amount' 'return 0'
broken rewards.End 'delete(rewardsPools, pool)' ''
without rewards.Add 'shares <= Max-p.Shares'
broken rewards.Add 'shares <= Max-p.Shares' 'shares < Max-p.Shares'
broken rewards.Add 'm.Shares += shares' 'm.Shares = shares'
broken rewards.Add 'p.Shares += shares' ''
broken rewards.Add 'p := current(pool)' 'p := load(pool)'
broken rewards.Add 'm := settled(p, key)' 'm := rewardsMembers.GetOr(key, rewardsMember{})'
without rewards.Remove 'shares <= m.Shares'
broken rewards.Remove 'shares <= m.Shares' 'shares < m.Shares'
broken rewards.Remove 'shares <= m.Shares' 'shares <= p.Shares'
broken rewards.Remove 'm.Shares -= shares' ''
broken rewards.Remove 'p.Shares -= shares' ''
broken rewards.Remove 'p := current(pool)' 'p := load(pool)'
broken rewards.Remove 'm := settled(p, key)' 'm := rewardsMembers.GetOr(key, rewardsMember{})'
broken rewards.Take 'm.Earned = 0' ''
broken rewards.Take 'p.Unpaid -= amount' ''
broken rewards.Take 'p := current(pool)' 'p := load(pool)'
broken rewards.Take 'm := settled(p, key)' 'm := rewardsMembers.GetOr(key, rewardsMember{})'
broken rewards.Share 'p.receive(amount)' ''
broken rewards.Share 'p.Held += amount' 'p.Held = amount'
broken rewards.Share 'p.advance()' ''
broken rewards.Share 'rewardsPools[pool] = p' ''
without rewards.Stream 'seconds > 0'
broken rewards.Stream 'seconds > 0' 'seconds > 1'
broken rewards.Stream 'p := current(pool)' 'p := load(pool)'
broken rewards.Stream 'p.receive(amount)' ''
broken rewards.Stream 'p.Amount - p.Released + amount' 'amount'
broken rewards.Stream 'p.Amount - p.Released + amount' 'p.Amount + amount'
broken rewards.Stream 'p.Released = 0' ''
broken rewards.Stream 'p.Elapsed = 0' ''
broken rewards.Stream 'rewardsPools[pool] = p' ''
broken rewards.Stop 'p := current(pool)' 'p := load(pool)'
broken rewards.Stop 'p.Unpaid -= amount' ''
broken rewards.Stop 'p.Held = 0' ''
broken rewards.Stop 'p.Amount = 0' ''
broken rewards.Stop 'p.Released = 0' ''
broken rewards.Stop 'rewardsPools[pool] = p' ''
broken rewards.Claimable 'current(pool)' 'load(pool)'
broken rewards.Shares '.Shares' '.Earned'
broken rewards.Known 'return rewardsMembers.Exists' 'return !rewardsMembers.Exists'
broken rewards.Total '.Shares' '.Unpaid'
broken rewards.Unpaid '.Unpaid' '.Shares'

# The example.
broken farm.Setup 'access.OnlyOwner()' ''
broken farm.Fund 'access.OnlyOwner()' ''
broken farm.Fund 'guard.AssetTransfer(tokens, txn.Sender, app.Address, reward, tokens.AssetAmount)' ''
broken farm.Fund 'app.Address, reward' 'app.Address, tokens.XferAsset'
broken farm.Fund 'txn.Sender, app.Address' 'tokens.Sender, app.Address'
broken farm.Fund 'txn.Sender, app.Address' 'txn.Sender, tokens.AssetReceiver'
without farm.Stake 'deposit.Amount == due' 'tokens.AssetAmount > 0'
broken farm.Stake 'due = 0' 'due = deposit.Amount'
broken farm.Stake 'guard.Payment(deposit, txn.Sender, app.Address, due)' ''
broken farm.Stake 'guard.AssetTransfer(tokens, txn.Sender, app.Address, staked, tokens.AssetAmount)' ''
broken farm.Stake 'app.Address, staked' 'app.Address, tokens.XferAsset'
broken farm.Unstake 'rewards.Remove(pool, txn.Sender, amount)' ''
broken farm.Unstake 'send.Asset(staked, txn.Sender, amount, 0)' ''
broken farm.Unstake 'refund(known)' '_ = known'
broken farm.Claim 'send.Asset(reward, txn.Sender, amount, 0)' ''
broken farm.Claim 'send.Asset(reward,' 'send.Asset(staked,'
broken farm.Claim 'refund(known)' '_ = known'
broken farm.refund 'known && ' ''
broken farm.refund ' && !rewards.Known(pool, txn.Sender)' ''
broken farm.Stop 'access.OnlyOwner()' ''
broken farm.Stop 'send.Asset(reward, txn.Sender, amount, 0)' ''
broken farm.Close 'access.OnlyOwner()' ''
broken farm.Close '_ = rewards.End(pool)' ''

# A draw. In ahead other sums reach the same multiples of eight only by chance.
broken beacon.ahead 'global.Round + Margin' 'global.Round'
broken beacon.ahead 'Every - 1' 'Every'
broken beacon.ahead ' + Every - 1' ''
broken beacon.ahead ' / Every * Every' ''
without beacon.Fix '!beaconRounds.Exists(draw)'
broken beacon.Fix 'beaconRounds[draw] = round' ''
broken beacon.Round 'Assert(ok' 'Assert(ok || true'
broken beacon.data 'Itob(app.ID) + ' ''
broken beacon.data ' + Itob(draw)' ' + Itob(0*draw)'
without beacon.Draw 'global.Round > round' 'len(value) == 32'
broken beacon.Draw 'global.Round > round' 'global.Round > round+1'
broken beacon.Draw 'delete(beaconRounds, draw)' ''
broken beacon.Missed 'global.Round <= round+Patience' 'false'
broken beacon.Missed 'global.Round <= round+Patience' 'global.Round < round+Patience'
broken beacon.Missed 'global.Round <= round+Patience' 'global.Round <= round+Patience+1'
broken beacon.Missed 'return len(arcs.Beacon{ApplicationID: beacon, Fee: 0}.Get(round, data(draw))) == 0' 'return len(arcs.Beacon{ApplicationID: beacon, Fee: 0}.Get(round, data(draw))) >= 0'
without beacon.Drop 'Missed(beacon, draw)'
broken beacon.Drop 'delete(beaconRounds, draw)' ''
broken beacon.Renew 'Drop(beacon, draw)' 'delete(beaconRounds, draw)'
without beacon.Pick 'n > 0'
broken beacon.Pick 'value+Itob(i)' 'value+Itob(0*i)'
broken beacon.Pick 'ExtractUint64(h, 0), ' '0, '
broken beacon.Pick 'ExtractUint64(h, 8)' '0'

without raffle.Create 'ticketPrice > 0' 'end > global.LatestTimestamp'
without raffle.Buy 'global.LatestTimestamp < until'
broken raffle.Buy 'global.LatestTimestamp < until' 'global.LatestTimestamp <= until'
broken raffle.Buy 'price+ticketBalance)' 'price)'
broken raffle.Buy 'guard.Payment(payment, txn.Sender, app.Address, price+ticketBalance)' 'guard.Payment(payment, txn.Sender, app.Address, payment.Amount)'
broken raffle.Buy 'guard.Payment(payment, txn.Sender, app.Address, price+ticketBalance)' 'guard.Payment(payment, payment.Sender, app.Address, price+ticketBalance)'
broken raffle.Buy 'sold++' ''
broken raffle.Buy 'left++' ''
without raffle.Close 'state == selling' 'global.LatestTimestamp >= until' 'sold > 0'
broken raffle.Close 'state = closed' ''
without raffle.Draw 'state == closed'
broken raffle.Draw 'beacon.Pick(value, 0, sold)' 'beacon.Pick(value, 1, sold)'
broken raffle.Draw 'winner = who' 'winner = txn.Sender'
broken raffle.Draw 'state = drawn' ''
without raffle.Miss 'state == closed'
broken raffle.Miss 'beacon.Drop(source, draw)' ''
broken raffle.Miss 'state = missed' ''
without raffle.Claim 'state == drawn'
broken raffle.Claim 'state = paid' ''
broken raffle.Claim 'price*sold' 'price*left'
without raffle.Refund 'state >= drawn'
broken raffle.Refund 'state == missed' 'state >= missed'
broken raffle.Refund 'delete(tickets, ticket)' ''
broken raffle.Refund 'left--' ''
without raffle.Delete 'txn.Sender == app.Creator' 'left == 0' 'state == paid || state == missed || sold == 0'

# Updates. Without the first Assert of Check the next line fails too, since both
# keys are written and deleted together. The test wants the text.
without upgrade.Start '!upgradeDelay.Exists()' 'delay > 0' 'window > 0' 'delay <= Longest' 'window <= Longest'
broken upgrade.Start 'upgradeDelay = delay' 'upgradeDelay = window'
broken upgrade.Start 'upgradeWindow = window' 'upgradeWindow = delay'
without upgrade.Announce 'len(digest) == 32'
broken upgrade.Announce 'global.LatestTimestamp + upgradeDelay' 'global.LatestTimestamp'
broken upgrade.Announce 'global.LatestTimestamp + upgradeDelay' 'global.LatestTimestamp + upgradeDelay - 1'
broken upgrade.Announce 'upgradeDigest = digest' ''
broken upgrade.Announce 'upgradeFrom = from' ''
broken upgrade.Announce 'until: from + upgradeWindow' 'until: from'
broken upgrade.forget 'upgradeDigest.Delete()' ''
broken upgrade.forget 'upgradeFrom.Delete()' ''
broken upgrade.forget 'Assert(ok' 'Assert(ok || true'
without upgrade.Check 'upgradeDigest.Exists()' 'global.LatestTimestamp >= from' 'global.LatestTimestamp <= from+upgradeWindow'
broken upgrade.Check 'forget() == digest' 'len(forget()) == len(digest)'
broken upgrade.Check 'global.LatestTimestamp >= from' 'global.LatestTimestamp > from'
broken upgrade.Check 'global.LatestTimestamp <= from+upgradeWindow' 'global.LatestTimestamp < from+upgradeWindow'
broken upgrade.Check 'global.LatestTimestamp <= from+upgradeWindow' 'global.LatestTimestamp <= from+upgradeWindow+1'
broken upgrade.Digest 'Itob(txn.NumApprovalProgramPages)' 'Itob(0)'
broken upgrade.Digest 'range txn.NumApprovalProgramPages' 'range 1'
broken upgrade.Digest 'txn.ApprovalProgramPages[i]' 'txn.ApprovalProgramPages[0*i]'
broken upgrade.Digest 'range txn.NumClearStateProgramPages' 'range 1'
broken upgrade.Digest 'txn.ClearStateProgramPages[i]' 'txn.ClearStateProgramPages[0*i]'
broken upgrade.Digest 'txn.ClearStateProgramPages[i]' 'Itob(i)'
broken upgrade.Digest 'Itob(txn.ExtraProgramPages)' 'Itob(0)'
broken upgrade.Digest 'Itob(txn.GlobalNumUint)' 'Itob(0)'
broken upgrade.Digest 'Itob(txn.GlobalNumByteSlice)' 'Itob(0)'
broken upgrade.Announced 'upgradeFrom.GetOr(0)' 'upgradeFrom.GetOr(1)'
broken upgrade.Pending 'upgradeDigest.Exists() && ' ''
broken upgrade.Pending 'global.LatestTimestamp <= upgradeFrom+upgradeWindow' 'true'
broken upgrade.Pending 'global.LatestTimestamp <= upgradeFrom+upgradeWindow' 'global.LatestTimestamp < upgradeFrom+upgradeWindow'
broken upgrade.Pending 'global.LatestTimestamp <= upgradeFrom+upgradeWindow' 'global.LatestTimestamp <= upgradeFrom'
broken upgrade.Rules 'return upgradeDelay, upgradeWindow' 'return upgradeWindow, upgradeDelay'

broken vault.Create 'ledger.Week, ' 'ledger.Week-1, '
broken vault.Deposit 'guard.Payment(payment, txn.Sender, app.Address, payment.Amount)' 'guard.Payment(payment, payment.Sender, app.Address, payment.Amount)'
broken vault.Deposit 'amount += has' 'amount = has'
broken vault.Deposit 'amount -= boxBalance' ''
broken vault.Withdraw 'delete(balances, txn.Sender)' ''
broken vault.Withdraw ' + boxBalance' ''
broken vault.Announce 'access.OnlyOwner()' ''
broken vault.Cancel 'access.OnlyOwner()' ''
broken vault.Cancel 'upgrade.Cancel()' ''
broken vault.Update 'access.OnlyOwner()' ''
broken vault.Update 'upgrade.Check()' ''

broken limited.Deposit 'txn.Sender, app.Address' 'payment.Sender, app.Address'
broken limited.Deposit 'amount += has' 'amount = has'
broken limited.Deposit 'amount -= boxBalance' ''
broken limited.Withdraw '!upgrade.Pending()' 'true'
broken limited.Withdraw '!upgrade.Pending()' 'false'
broken limited.Withdraw 'access.Running()' ''
broken limited.Withdraw 'ratelimit.Use(out, amount, ' 'ratelimit.Use(out, 0*amount, '
without limited.Withdraw 'amount <= has'
broken limited.Withdraw 'delete(balances, txn.Sender)' ''
broken limited.Withdraw 'amount += boxBalance' ''
broken limited.Withdraw 'balances[txn.Sender] = has - amount' ''
broken limited.Announce 'access.OnlyOwner()' ''
broken limited.Cancel 'access.OnlyOwner()' ''
broken limited.Cancel 'upgrade.Cancel()' ''
broken limited.Update 'access.OnlyOwner()' ''
broken limited.Update 'upgrade.Check()' ''

# Limits.
flow='(b *ratelimitBucket) flow'
free='(b ratelimitBucket) free'
broken ratelimit.flow 'seconds > 0' 'true' "$flow"
broken ratelimit.flow 'b.Last = global.LatestTimestamp' '' "$flow"
broken ratelimit.flow 'passed >= seconds' 'passed > seconds' "$flow"
broken ratelimit.flow 'passed >= seconds' 'false' "$flow"
broken ratelimit.flow 'parts > b.Parts' 'false' "$flow"
broken ratelimit.flow 'parts > b.Parts' 'parts >= b.Parts' "$flow"
broken ratelimit.flow 'units+borrow > b.Used' 'units > b.Used' "$flow"
broken ratelimit.flow 'b.Used -= units + borrow' 'b.Used -= units' "$flow"
broken ratelimit.flow 'b.Parts = SubWrap(b.Parts, parts)' '' "$flow"
broken ratelimit.flow 'MulWide(capacity, passed)' 'MulWide(capacity, passed+1)' "$flow"
broken ratelimit.free 'used++' '' "$free"
broken ratelimit.free 'min(used, capacity)' 'used' "$free"
broken ratelimit.Use 'amount <= b.free(capacity)' 'true'
broken ratelimit.Use 'amount <= b.free(capacity)' 'amount < b.free(capacity)'
broken ratelimit.Use 'amount <= b.free(capacity)' 'amount <= capacity'
broken ratelimit.Use 'b.Used += amount' 'b.Used = amount'
broken ratelimit.Use 'ratelimitBuckets[key] = b' ''
without ratelimit.Drop 'b.Used == 0' 'b.Parts == 0'
broken ratelimit.Drop 'b.Used == 0 && b.Parts == 0' 'b.free(capacity) == capacity'
broken ratelimit.Drop 'delete(ratelimitBuckets, key)' ''
broken ratelimit.Reset 'delete(ratelimitBuckets, key)' ''

broken bank.Setup 'access.OnlyOwner()' ''
broken bank.Open 'guard.Payment(payment, txn.Sender, app.Address, accountBox)' ''
without bank.Open '!balances.Exists(txn.Sender)'
broken bank.Deposit 'guard.AssetTransfer(tokens, txn.Sender, app.Address, held, tokens.AssetAmount)' ''
broken bank.Withdraw 'access.Running()' ''
broken bank.Withdraw 'amount <= balances[txn.Sender]' 'true'
broken bank.Withdraw 'ratelimit.Use(out, amount, daily, ledger.Day)' ''
broken bank.Withdraw 'balances[txn.Sender] -= amount' ''
broken bank.Withdraw 'ledger.Day' 'ledger.Day/2'

# Claims.
broken claims.Owe 'amount == 0' 'false'
broken claims.Owe 'amount <= ^uint64(0)-total' 'true'
broken claims.Owe 'amount <= ^uint64(0)-total' 'amount < ^uint64(0)-total'
broken claims.Owe 'claimsTotals[id] = total + amount' ''
broken claims.Owe 'claimsOwed.GetOr(debt, 0) + amount' 'amount'
broken claims.Owe 'Asset: id' 'Asset: 0'
broken claims.Take 'known, ErrNothing' 'known || true, ErrNothing'
broken claims.Take 'delete(claimsOwed, debt)' ''
broken claims.Take 'claimsTotals[id] - amount' 'claimsTotals[id]'
broken claims.Take 'rest == 0' 'false'
broken claims.Take 'delete(claimsTotals, id)' ''
broken claims.Owed '0)' '1)'
broken claims.Total '0)' '1)'
broken claims.Free 'ledger.Spendable(app.Address)' 'ledger.Spendable(app.Address) + 1'
broken claims.Free 'has = units' 'has = units + 1'
broken claims.Free 'min(has, Total(id))' '0'
broken claims.Free 'min(has, Total(id))' 'Total(id)'
without claims.Once '!claimsDone.Part(page)[index%PageSize]'
broken claims.Once 'claimsDone.Part(page)[index%PageSize] = true' ''
broken claims.Once 'index / PageSize' '0*index'
broken claims.Once 'List: list' 'List: 0*list'
broken claims.Used 'claimsDone.Exists(page) && ' ''
broken claims.Used 'claimsDone.Part(page)[index%PageSize]' 'true'
broken claims.Forget 'Page: page' 'Page: 0*page'

without airdrop.Create 'end > global.LatestTimestamp'
broken airdrop.Setup 'access.OnlyOwner()' ''
without airdrop.use 'global.LatestTimestamp < until' 'hash == root'
broken airdrop.use 'global.LatestTimestamp < until' 'global.LatestTimestamp <= until'
broken airdrop.use 'claims.Once(list, index)' ''
broken airdrop.use '+Itob(amount)' ''
broken airdrop.use '+AddressBytes(who)' ''
broken airdrop.use '"\x00"+' ''
broken airdrop.use 'at%2 == 0' 'at%2 != 0'
broken airdrop.Claim 'ledger.HoldsAsset(who, given)' 'ledger.HoldsAsset(who, given) || true'
broken airdrop.ClaimLater 'app.Address, deposit(who))' 'app.Address, payment.Amount)'
broken airdrop.ClaimLater 'guard.Payment(payment, txn.Sender, ' 'guard.Payment(payment, payment.Sender, '
broken airdrop.ClaimLater 'claims.Owe(given, who, amount)' ''
without airdrop.ClaimLater 'amount > 0'
broken airdrop.deposit 'claims.Owed(given, who) > 0' 'false'
broken airdrop.Take 'send.Payment(txn.Sender, claims.DebtBalance, 0)' ''
broken airdrop.Close 'access.OnlyOwner()' ''
without airdrop.Close 'global.LatestTimestamp >= until'
broken airdrop.Close 'claims.Free(given)' 'claims.Free(given) + claims.Total(given)'
broken airdrop.Close 'first+page' 'first+page+1'
broken airdrop.Close 'first+page' 'page'
broken airdrop.Close 'send.Payment(txn.Sender, claims.Free(0), 0)' ''

broken together.Sweep 'rewards.Unpaid(pool)' '0'

# The examples for NFTs.
without auction.Create 'lowest > 0' 'end > global.LatestTimestamp'
without auction.Setup 'txn.Sender == seller' 'payment.Amount >= reserve'
broken auction.Setup 'freeze == Zero()' 'freeze == freeze'
broken auction.Setup 'clawback == Zero()' 'clawback == clawback'
broken auction.Setup 'guard.Payment(payment, seller, ' 'guard.Payment(payment, payment.Sender, '
without auction.Start 'state == empty'
broken auction.Start 'item, 1)' 'item, nft.AssetAmount)'
broken auction.next 'highest == 0' 'false'
broken auction.next 'max(highest/raise, 1)' 'highest/raise'
broken auction.next 'max(highest/raise, 1)' '1'
without auction.Bid 'state == running' 'global.LatestTimestamp < until' 'payment.Amount >= next()+deposit'
broken auction.Bid 'global.LatestTimestamp < until' 'global.LatestTimestamp <= until'
broken auction.Bid 'next()+deposit' 'next()'
broken auction.Bid 'guard.Payment(payment, txn.Sender, ' 'guard.Payment(payment, payment.Sender, '
broken auction.Bid 'claims.Owe(0, bidder, highest+deposit)' ''
broken auction.Bid 'highest+deposit)' 'highest)'
broken auction.Bid 'payment.Amount - deposit' 'payment.Amount'
broken auction.Bid 'bidder = txn.Sender' ''
broken auction.Bid 'max(until, global.LatestTimestamp+extension)' 'until'
broken auction.Bid 'max(until, global.LatestTimestamp+extension)' 'global.LatestTimestamp + extension'
without auction.Settle 'state == running' 'global.LatestTimestamp >= until'
broken auction.Settle 'highest == 0' 'false'
broken auction.Settle 'claims.Owe(item, bidder, 1)' 'claims.Owe(item, seller, 1)'
broken auction.Settle 'claims.Owe(0, seller, highest)' 'claims.Owe(0, seller, highest+deposit)'
broken auction.Take 'txn.Sender == bidder' 'false'
broken auction.Take 'txn.Sender == bidder' 'true'
without auction.Delete 'txn.Sender == seller' 'state != running' 'claims.Total(0) == 0' 'claims.Total(item) == 0'

without royalty.Create 'share < parts' 'to != Zero()'
broken royalty.Mint 'access.OnlyOwner()' ''
broken royalty.Mint 'DefaultFrozen: true' 'DefaultFrozen: false'
without royalty.Mint 'spare() >= nft'
broken royalty.Mint 'spare() >= nft' 'claims.Free(0) >= nft'
broken royalty.Deliver 'access.OnlyOwner()' ''
broken royalty.Deliver 'ours(id)' ''
broken royalty.Deliver 'delete(offers, id)' ''
broken royalty.Deliver 'send.Payment(old.Seller, offerBox, 0)' ''
broken royalty.Deliver 'Balance(old.Seller)+offerBox >= MinBalance(old.Seller)' 'true'
broken royalty.Deliver 'Balance(old.Seller)+offerBox >= MinBalance(old.Seller)' 'false'
broken royalty.Offer 'ours(id)' ''
without royalty.Offer 'price > 0'
without royalty.ours 'id > 255'
broken royalty.ours 'maker == app.Address' 'maker == maker'
broken royalty.Offer 'app.Address, offerBox)' 'app.Address, payment.Amount)'
broken royalty.Offer 'holds(id, txn.Sender)' ''
broken royalty.Offer 'offers.Exists(id)' 'false'
broken royalty.holds 'units == 1' 'units <= 1'
broken royalty.Withdraw 'offers[id].Seller == txn.Sender' 'offers.Exists(id)'
broken royalty.Withdraw 'delete(offers, id)' ''
broken royalty.Buy 'open, "no offer"' 'open || true, "no offer"'
broken royalty.Buy 'app.Address, o.Price)' 'app.Address, payment.Amount)'
broken royalty.Buy 'holds(id, o.Seller)' ''
broken royalty.Buy 'delete(offers, id)' ''
broken royalty.Buy 'claims.Owe(0, receiver, royalty)' ''
broken royalty.Buy 'MulDiv(o.Price, rate, parts)' 'o.Price / parts * rate'
broken royalty.Buy '-royalty+offerBox' '-royalty'
broken royalty.Spare 'access.OnlyOwner()' 'access.Running()'
broken royalty.Spare 'spare()' 'claims.Free(0)'
broken royalty.spare 'claims.Total(0) == 0' 'false'
broken royalty.spare 'claims.Total(0) == 0' 'true'
broken royalty.spare 'debtBoxes' 'claims.DebtBalance'
broken royalty.spare 'claims.Free(0)' 'claims.Free(0) - 1'

try() { # name of a copy
  local label=${1#*.} log="$out/broken/$1.log" first all code=0
  local package=${label%%.*}
  (cd test && X_BROKEN="$out/broken/$1" "$out/check" -test.short -test.v -test.run "$(<"$out/$package.tests")") >"$log" 2>&1 || code=$?
  all=$(grep '_test.go:[0-9]*: WRONG ' "$log" | cut -d : -f 4- | cut -c 1-160) || true
  first=${all%%$'\n'*}
  if [[ "$label" == *.none ]]; then
    if [[ "$code" == 0 ]] && grep -q '^--- PASS: Test' "$log"; then echo "$1 passes"; else echo "WRONG $1 fails"; fi
  elif [[ "$code" == 0 ]]; then
    echo "WRONG $1 survives: $(<"$out/broken/$1/change")"
  # Every complaint must be one of the comparisons: no failed build, no crash, no lost node.
  elif [[ -z "$first" ]] || grep -q 'panic:' "$log" || grep '^ *[a-z_]*\.go:[0-9]*: ' "$log" | grep -vq ': WRONG '; then
    echo "WRONG $1 fails for another reason: $(<"$out/broken/$1/change"): $(grep '^ *[a-z_]*\.go:[0-9]*: \|panic:' "$log" | grep -m 1 -v ': WRONG ' | cut -c 1-240)"
  else
    echo "$1 caught: $(<"$out/broken/$1/change"):$first"
  fi
  rm -r -- "$out/broken/$1" "$log"
}
export -f try
began=$SECONDS
wanted=$(printf '%s|' "${@:-[a-z0-9]*}")
printf '%s\n' "${mutants[@]}" | grep -E "^[0-9]*\.(${wanted%|})\." >"$out/list"
xargs -P "${STDLIB_JOBS:-3}" -I{} bash -c 'try "$1"' _ {} <"$out/list" | tee "$out/result"
if grep '^WRONG' "$out/result" >&2; then exit 1; fi
[[ $(wc -l <"$out/result") == $(wc -l <"$out/list") ]]
cut -d . -f 2 "$out/list" | sort | uniq -c | awk '{print $2, $1 - 1 " copies"}'
echo "$(grep -c ': .* -> ' "$out/result") copies noticed in $((SECONDS - began)) seconds"
