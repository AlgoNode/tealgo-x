#!/usr/bin/env bash
# Usage: TEALGO_ALGOD=/some/dir/algod exp/mutants.sh [package ...]
# Break one function of the experiments at a time, and of the example contracts
# that use them, of all of them without an argument. A contract has the name of its
# Go package, such as campaign for testdata/fairshare.go. TestLibrary in
# exp/ledger must complain about that function by name for each copy. Every
# condition of an Assert and of a returned bool is taken out once. STDLIB_JOBS copies
# run at a time, 3 by default.
#
# "refused by another check" means that the input is still refused, only with
# another text or by an instruction. A comment says which copies change no result
# for any input. They are not in the list, because no test can notice them.
set -euo pipefail
export TEALGO_FALLBACK=refuse
cd "$(dirname "$0")/.."
: "${TEALGO_ALGOD:?name an algod program}"
export GOWORK=off GOAVM_ROOT=$PWD
out=$(mktemp -d "${TMPDIR:?use a private scratch directory}/exp.XXXXXXXX")
export out
trap 'rm -rf -- "$out"' EXIT
suite=exp/ledger
go -C "$suite" test -c -o "$out/check" .

packages=(contingent fairshare matching netting quota reserves rewards)
# The contracts that keep state, by the names of their packages.
declare -A contracts=([acquisition]=contingent [campaign]=fairshare [challenge]=quota [clearing]=netting
  [pool]=reserves [quotes]=matching [treasury]=rewards)
# A copy is a module of its own, with the packages and the contracts of the test.
tree=(go.mod exp/testdata "${packages[@]/#/exp/}")
place() { if [[ -v contracts[$1] ]]; then echo "exp/testdata/${contracts[$1]}.go"; else echo "exp/$1/$1.go"; fi; }
# shellcheck source=broken.sh
source ./broken.sh
for package in "${packages[@]}" "${!contracts[@]}"; do
  label=$package.none
  add "$package" "$(<"$(place "$package")")" # control, the unchanged package
done
# package.Function, conditions. Each one is always true in one copy.
without() {
  local name=$1 condition
  shift
  for condition; do broken "$name" "$condition" true; done
}

# Contingent offers. Without threshold > 0 the subtraction refuses a zero.
without contingent.FailureReserve 'threshold > 0' 'threshold <= 64'
broken contingent.FailureReserve 'threshold <= 64' 'threshold < 64'
broken contingent.FailureReserve '(threshold - 1) * bonus' 'threshold * bonus'
broken contingent.FailureReserve '(threshold - 1) * bonus' 'MulWrap(threshold-1, bonus)'
broken contingent.Reserve 'max(failure, threshold*price)' 'failure'
broken contingent.Reserve 'max(failure, ' 'max(failure-failure, '
broken contingent.Reserve 'max(' 'min('
broken contingent.Reserve 'threshold*price' 'price'
broken contingent.Reserve 'threshold*price' 'MulWrap(threshold, price)'
broken contingent.Reserve 'FailureReserve(threshold, bonus)' 'FailureReserve(threshold, price)'
# More than 64 owners are also refused by the shift.
without contingent.Succeeded 'threshold > 0' 'threshold <= owners' 'owners <= 64' 'owners == 64 || accepted>>owners == 0' 'n <= threshold' 'n == threshold'
broken contingent.Succeeded 'owners <= 64' 'owners < 64'
broken contingent.Succeeded 'threshold <= owners' 'threshold < owners'
broken contingent.Succeeded 'owners == 64' false
broken contingent.Succeeded 'accepted>>owners' 'accepted>>(owners-1)'
broken contingent.Succeeded 'n <= threshold' 'n < threshold'
broken contingent.Succeeded 'n == threshold' 'n != threshold'
broken contingent.Succeeded '(mask >> 1)' 'mask' count
broken contingent.Succeeded '0x5555555555555555' '0x5555555555555554' count
broken contingent.Succeeded '0x5555555555555555' '0x1555555555555555' count
broken contingent.Succeeded '(mask & 0x3333333333333333)' '(mask & 0x3333333333333331)' count
broken contingent.Succeeded '(mask & 0x3333333333333333)' '(mask & 0x1333333333333333)' count
broken contingent.Succeeded '((mask >> 2) & 0x3333333333333333)' '((mask >> 2) & 0x3333333333333331)' count
broken contingent.Succeeded '((mask >> 2) & 0x3333333333333333)' '((mask >> 2) & 0x1333333333333333)' count
broken contingent.Succeeded '+ ((mask >> 2) & 0x3333333333333333)' '' count
broken contingent.Succeeded '+ (mask >> 4)' '' count
broken contingent.Succeeded '0x0f0f0f0f0f0f0f0f' '0x070f0f0f0f0f0f0f' count
broken contingent.Succeeded '0x0f0f0f0f0f0f0f0f' '0x0f0f0f0f0f0f0f07' count
broken contingent.Succeeded '0x0101010101010101' '0x0001010101010101' count
broken contingent.Succeeded '0x0101010101010101' '0x0101010101010100' count
broken contingent.Succeeded '>> 56' '>> 57' count
without contingent.Accept '!Succeeded(accepted, owners, threshold)' 'owner < owners' 'accepted&bit == 0'
broken contingent.Accept 'owner < owners' 'owner <= owners'
broken contingent.Accept '1 << owner' '2 << owner'
broken contingent.Accept 'accepted | bit' 'bit'
broken contingent.Accept 'accepted | bit' 'accepted'
# An owner out of the roster has no acceptance either, so the last check refuses it.
without contingent.Claim 'owner < owners' 'claimed&accepted == claimed' 'accepted&bit != 0' 'claimed&bit == 0'
broken contingent.Claim 'Succeeded(accepted, owners, threshold)' true
broken contingent.Claim 'Succeeded(accepted, owners, threshold)' false
broken contingent.Claim 'Assert(closed, "book open")' ''
broken contingent.Claim '1 << owner' '1'
broken contingent.Claim 'return claimed | bit, price' 'return bit, price'
broken contingent.Claim 'return claimed | bit, price' 'return claimed, price'
broken contingent.Claim 'return claimed | bit, price' 'return claimed | bit, bonus'
broken contingent.Claim 'return claimed | bit, bonus' 'return bit, bonus'
broken contingent.Claim 'return claimed | bit, bonus' 'return claimed, bonus'
broken contingent.Claim 'return claimed | bit, bonus' 'return claimed | bit, price'
# With price == bonus nothing changes. Below it the subtraction refuses the call.
without contingent.Terms 'price > bonus' 'ceiling < price-bonus'
broken contingent.Terms 'ceiling < price-bonus' 'ceiling <= price-bonus'
broken contingent.Terms 'price-bonus' 'price'

# Crowdfunding. A contribution above 10,000 is also refused by the budget. A share
# above the budget makes another sum, unless the sum overflows.
without fairshare.Verify 'len(plan) == 120' 'a > 0' 'b > 0' 'c > 0' 'a <= most' 'b <= most' 'c <= most' \
  'budget <= most' 'x <= budget' 'y <= budget' 'z <= budget' 'x+y+z == budget' \
  'ax <= 10' 'ay <= 10' 'az <= 10' 'bx <= 10' 'by <= 10' 'bz <= 10' 'cx <= 10' 'cy <= 10' 'cz <= 10' 'u > 0' 'v > 0' 'w > 0'
broken fairshare.Verify 'len(plan) == 120' 'len(plan) >= 120'
for v in ax ay az bx by bz cx cy cz; do broken fairshare.Verify "$v <= 10" "$v < 10"; done
broken fairshare.Verify 'budget <= most' 'budget < most'
broken fairshare.Verify 'x <= budget' 'x < budget'
for at in 0 8 16 24 32 40 48 56 64 72 80 88 96 104 112; do
  broken fairshare.Verify "ExtractUint64(plan, $at)" "ExtractUint64(plan, $(((at + 8) % 120)))"
done
for term in ax\*x ay\*y az\*z bx\*x by\*y bz\*z cx\*x cy\*y cz\*z first\*ax second\*bx third\*cx first\*ay second\*by third\*cy first\*az second\*bz third\*cz; do
  broken fairshare.Verify "$term" 0
done
broken fairshare.Verify 'limit := u * v * w' 'limit := u * v'
broken fairshare.Verify 'first := a * v * w' 'first := a * u * w'
broken fairshare.Verify 'first := a * v * w' 'first := v * w'
broken fairshare.Verify 'second := b * u * w' 'second := b * v * w'
broken fairshare.Verify 'second := b * u * w' 'second := u * w'
broken fairshare.Verify 'third := c * u * v' 'third := c * u * w'
broken fairshare.Verify 'third := c * u * v' 'third := u * v'
for p in x y z; do
  broken fairshare.Verify "first*a$p+second*b$p+third*c$p <= limit" true
  broken fairshare.Verify "first*a$p+second*b$p+third*c$p <= limit" "first*a$p+second*b$p+third*c$p < limit"
done
# A deadline before the cutoff is also refused by the subtraction.
without fairshare.Snapshot 'len(donors) == 96' 'len(projects) == 96' 'len(plan) == 120' 'cutoff > 0' 'deadline > cutoff' 'deadline-cutoff >= 10'
broken fairshare.Snapshot 'deadline-cutoff >= 10' 'deadline-cutoff > 10'
broken fairshare.Snapshot 'deadline-cutoff >= 10' 'deadline-cutoff >= 9'
broken fairshare.Snapshot 'TealGo/CL15/windows' 'TealGo/CL15/window'
broken fairshare.Snapshot '+global.GenesisHash' ''
broken fairshare.Snapshot '+Itob(app.ID)' ''
broken fairshare.Snapshot '+Itob(cutoff)' ''
broken fairshare.Snapshot '+Itob(deadline)' ''
broken fairshare.Snapshot 'Itob(cutoff)+Itob(deadline)' 'Itob(deadline)+Itob(cutoff)'
broken fairshare.Snapshot '+donors' ''
broken fairshare.Snapshot '+projects' ''
broken fairshare.Snapshot 'donors+projects' 'projects+donors'
broken fairshare.Snapshot '+plan)' ')'

# Matching. No input tells these from the original:
# a > half for a >= half, since both ways give half of b, rounded down, at a == half.
# b < gap for b <= gap, since the rest of the function gives zero at b == gap.
# b alone for Greedy(a, b), since with a >= half and b <= capacity the average is never above a.
broken matching.Greedy 'min(a, b)' 'a'
broken matching.Greedy 'min(a, b)' 'b'
broken matching.Greedy 'min(a, b)' 'max(a, b)'
without matching.Fractional 'capacity > 0' 'a <= capacity' 'b <= capacity'
broken matching.Fractional 'a <= capacity' 'a < capacity'
broken matching.Fractional 'b <= capacity' 'b < capacity'
broken matching.Fractional 'capacity/2 + capacity%2' 'capacity/2'
broken matching.Fractional 'capacity/2 + capacity%2' 'capacity/2 + 1'
broken matching.Fractional 'a >= half' true
broken matching.Fractional 'a >= half' false
broken matching.Fractional 'min(Greedy(a, b), math.Average(a-half, b))' 'math.Average(a-half, b)'
broken matching.Fractional 'math.Average(a-half, b)' 'math.Average(a, a)'
broken matching.Fractional 'math.Average(a-half, b)' 'math.Average(a, b)'
broken matching.Fractional 'math.Average(a-half, b)' 'math.Average(0, a-half+b)'
broken matching.Fractional 'gap := half - a' 'gap := half'
broken matching.Fractional 'b <= gap' false
broken matching.Fractional 'return 0' 'return 1'
broken matching.Fractional 'min(a, (b-gap)/2)' '(b-gap)/2'
broken matching.Fractional 'min(a, (b-gap)/2)' 'a'
broken matching.Fractional '(b-gap)/2' '(b-gap+1)/2'
without matching.Verify 'fill > 0' 'capacity > 0' 'a <= capacity' 'b <= capacity' 'Fractional(a, b, capacity) == fill'
broken matching.Verify 'Fractional(a, b, capacity) == fill' 'Fractional(a, b, capacity) >= fill'
broken matching.Verify 'Fractional(a, b, capacity) == fill' 'Fractional(a, b, capacity) <= fill'
without matching.Residual 'fill <= Greedy(a, b)'
broken matching.Residual 'fill <= Greedy(a, b)' 'fill < Greedy(a, b)'
broken matching.Residual 'a - fill, b - fill' 'b - fill, a - fill'
broken matching.Residual 'a - fill, b - fill' 'a, b - fill'
broken matching.Residual 'a - fill, b - fill' 'a - fill, b'

# Netting. n <= 8 changes no result, because the size is 3, 4 or 8. It gives the
# compiler a bound for the loops.
broken netting.Cycle3 'min(ab, bc, ca)' 'min(ab, bc)'
broken netting.Cycle3 'min(ab, bc, ca)' 'min(ab, ca)'
broken netting.Cycle3 'min(ab, bc, ca)' 'min(bc, ca)'
broken netting.Cycle4 'min(ab, bc, cd, da)' 'min(ab, cd, da)'
broken netting.Cycle4 'min(ab, bc, cd, da)' 'min(bc, cd, da)'
broken netting.Cycle4 'min(ab, bc, cd, da)' 'min(ab, bc, cd)'
broken netting.Cycle4 'min(ab, bc, cd, da)' 'min(ab, bc, da)'
broken netting.Cycle8 'Cycle4(ab, bc, cd, de)' 'Cycle4(ef, fg, gh, ha)'
broken netting.Cycle8 'Cycle4(ef, fg, gh, ha)' 'Cycle4(ab, bc, cd, de)'
broken netting.Settle 'n == 3 || n == 4 || n == 8' true
broken netting.Settle 'n == 3' false
broken netting.Settle 'n == 4' false
broken netting.Settle 'n == 8)' 'false)'
broken netting.Settle 'n == 4' 'n == 5'
without netting.Settle 'len(debts) == n*8' 'GetBit(seen, id) == 0' 'offset > 0'
broken netting.Settle 'len(debts) == n*8' 'len(debts) >= n*8'
broken netting.Settle 'SetBit(seen, id, 1)' seen
broken netting.Settle 'SetBit(seen, id, 1)' 'SetBit(ZeroBytes(32), id, 1)'
broken netting.Settle 'min(offset, ExtractUint64(debts, 8*i))' offset
broken netting.Settle 'min(offset, ExtractUint64(debts, 8*i))' 'ExtractUint64(debts, 8*i)'
broken netting.Settle 'offset := ExtractUint64(debts, 0)' 'offset := uint64(0)'
broken netting.Settle 'uint64(parties[i])' 'uint64(parties[i]) % 128'
broken netting.Settle 'ExtractUint64(debts, 8*i) - offset' 'ExtractUint64(debts, 8*i)'
broken netting.Settle 'out += ' 'out = '
without netting.Verify 'Settle(parties, debts) == residuals'
broken netting.Verify 'Settle(parties, debts) == residuals' 'len(Settle(parties, debts)) == len(residuals)'

# Quotas. In Droop these change no result: without voters > 0 there are no
# supporters and 0 > 0 is false. Without seats > 0 no size fits.
without quota.Droop 'supporters <= voters' 'seats <= 64' 'size > 0' 'size <= seats' 'supporters > MulDiv(voters, size, seats+1)'
broken quota.Droop 'seats <= 64' 'seats < 64'
broken quota.Droop 'supporters <= voters' 'supporters < voters'
broken quota.Droop 'size <= seats' 'size < seats'
broken quota.Droop 'supporters > MulDiv' 'supporters >= MulDiv'
broken quota.Droop 'seats+1' 'seats'
broken quota.Droop 'seats+1' 'seats+2'
broken quota.Droop 'MulDiv(voters, size, seats+1)' 'voters*size/(seats+1)'
broken quota.Droop 'MulDiv(voters, size, seats+1)' 'voters/(seats+1)*size'
broken quota.Supports '(x >> 1)' x count
broken quota.Supports '0x5555555555555555' '0x5555555555555554' count
broken quota.Supports '0x5555555555555555' '0x1555555555555555' count
broken quota.Supports '(x & 0x3333333333333333)' '(x & 0x3333333333333331)' count
broken quota.Supports '(x & 0x3333333333333333)' '(x & 0x1333333333333333)' count
broken quota.Supports '((x >> 2) & 0x3333333333333333)' '((x >> 2) & 0x3333333333333331)' count
broken quota.Supports '((x >> 2) & 0x3333333333333333)' '((x >> 2) & 0x1333333333333333)' count
broken quota.Supports '+ (x >> 4)' '' count
broken quota.Supports '0x0f0f0f0f0f0f0f0f' '0x070f0f0f0f0f0f0f' count
broken quota.Supports '0x0f0f0f0f0f0f0f0f' '0x0f0f0f0f0f0f0f07' count
broken quota.Supports 'x += x >> 8' '' count
broken quota.Supports 'x += x >> 16' '' count
broken quota.Supports 'x += x >> 32' '' count
broken quota.Supports 'x & 127' 'x & 63' count
broken quota.Supports 'x & 127' x count
broken quota.Supports 'count(ballot&proposal) > ' 'count(ballot&proposal) >= '
broken quota.Supports 'ballot&proposal' proposal
broken quota.Supports 'ballot&winners' winners
broken quota.Supports 'count(ballot&proposal) > count(ballot&winners)' 'count(ballot&winners) > count(ballot&proposal)'
# A voter from 64 on is also refused by the shift.
without quota.AddSupport 'voter < 64' 'seen&eligible == seen' 'eligible&bit != 0' 'seen&bit == 0' 'Supports(ballot, winners, proposal)'
broken quota.AddSupport 'voter < 64' 'voter < 63'
broken quota.AddSupport '1 << voter' '1'
broken quota.AddSupport 'Supports(ballot, winners, proposal)' 'Supports(ballot, proposal, winners)'
broken quota.AddSupport 'seen | bit' bit
broken quota.AddSupport 'seen | bit' seen
without quota.Blocks 'proposal&winners != proposal' 'seen&eligible == seen' 'Droop(count(seen), count(eligible), count(winners), count(proposal))'
broken quota.Blocks 'proposal&winners != proposal' 'proposal&winners == 0'
broken quota.Blocks 'proposal&winners != proposal' 'proposal != winners'
broken quota.Blocks 'count(seen)' 'count(eligible)'
broken quota.Blocks 'count(eligible)' 'uint64(64)'
broken quota.Blocks 'count(winners)' 'uint64(64)'
broken quota.Blocks 'count(winners), count(proposal)' 'count(winners), uint64(1)'

# Reserves
without reserves.Active 'num > 0' 'num <= den'
broken reserves.Active 'num <= den' 'num < den'
broken reserves.Active 'MulDiv(total, num, den)' 'total*num/den'
broken reserves.Active 'MulDiv(total, num, den)' 'total/den*num'
broken reserves.Active 'MulDiv(total, num, den)' total
without reserves.Open 'round > 0' 'last <= round' 'a <= x' 'b <= y' 'num > 0' 'num <= den'
broken reserves.Open 'last <= round' 'last < round'
broken reserves.Open 'a <= x' 'a < x'
broken reserves.Open 'b <= y' 'b < y'
broken reserves.Open 'num <= den' 'num < den'
broken reserves.Open 'last == round' true
broken reserves.Open 'last == round' false
broken reserves.Open 'return a, b' 'return b, a'
broken reserves.Open 'return a, b' 'return x, y'
broken reserves.Open 'Active(x, num, den), Active(y, num, den)' 'Active(y, num, den), Active(x, num, den)'
broken reserves.Open 'Active(x, num, den), Active(y, num, den)' 'Active(x, num, den), y'
broken reserves.Open 'Active(x, num, den), Active(y, num, den)' 'x, Active(y, num, den)'
without reserves.Quote 'a > 0' 'b > 0' 'amount > 0'
broken reserves.Quote 'a+1+amount' 'a+amount'
broken reserves.Quote 'a+1+amount' 'a+2+amount'
broken reserves.Quote 'a+1+amount' 'a'
broken reserves.Quote 'MulDiv(b, amount, a+1+amount)' 'MulDiv(a, amount, b+1+amount)'
broken reserves.Quote 'MulDiv(b, amount, a+1+amount)' 'b*amount/(a+1+amount)'
broken reserves.Quote 'MulDiv(b, amount, a+1+amount)' 'MulDiv(b, amount, a+1+amount) + 1'
broken reserves.Quote 'a+1+amount' 'AddWrap(a+1, amount)'
without reserves.Swap 'a <= x' 'b <= y' 'out > 0' 'out >= least'
broken reserves.Swap 'a <= x' 'a < x'
broken reserves.Swap 'b <= y' 'b < y'
broken reserves.Swap 'out >= least' 'out > least'
broken reserves.Swap 'Quote(a, b, amount)' 'Quote(x, y, amount)'
# The fault that an outside audit found: the price of the whole pool as a limit.
broken reserves.Swap 'Quote(a, b, amount)' 'min(Quote(a, b, amount), Quote(x, y, amount))'
broken reserves.Swap 'x + amount' x
broken reserves.Swap 'y - out' y
broken reserves.Swap 'a + amount' a
broken reserves.Swap 'b - out, out' 'b, out'
broken reserves.Swap 'b - out, out' 'b - out, least'

# Rewards. An empty target is also refused by the division.
broken rewards.Power2 'target > 0' true fullness
broken rewards.Power2 'min(balance, target)' balance fullness
broken rewards.Power2 'min(balance, target)' target fullness
broken rewards.Power2 'MulDiv(min(balance, target), Scale, target)' 'min(balance, target)*Scale/target' fullness
broken rewards.Power2 'MulDiv(x, x, Scale)' x square
broken rewards.Power2 'MulDiv(x, x, Scale)' 'MulDiv(x, x, Scale) + 1' square
broken rewards.Power2 'square(fullness(balance, target))' 'fullness(balance, target)'
broken rewards.Power4 'square(Power2(balance, target))' 'Power2(balance, target)'
broken rewards.Power8 'square(Power4(balance, target))' 'Power4(balance, target)'
broken rewards.Power16 'square(Power8(balance, target))' 'Power8(balance, target)'
broken rewards.Power22 'square(square(x))' 'square(x)'
broken rewards.Power22 'MulDiv(x4, x, Scale)' x4
broken rewards.Power22 'MulDiv(square(x5), x, Scale)' 'square(x5)'
broken rewards.Power22 'MulDiv(square(x5), x, Scale)' 'MulDiv(x5, x, Scale)'
broken rewards.Power22 'return square(x11)' 'return x11'
broken rewards.Power22 'return square(x11)' 'return MulDiv(x11, MulDiv(x5, MulDiv(x5, x, Scale), Scale), Scale)'
broken rewards.Power32 'square(Power16(balance, target))' 'Power16(balance, target)'
without rewards.Blend 'weight <= Scale' 'members > 0' 'contribution <= total'
broken rewards.Blend 'weight <= Scale' 'weight < Scale'
broken rewards.Blend 'contribution <= total' 'contribution < total'
broken rewards.Blend 'total == 0' false
broken rewards.Blend 'return budget / members' 'return MulDiv(budget, weight, Scale) / members'
broken rewards.Blend 'MulDiv(budget, weight, Scale)' budget
broken rewards.Blend 'MulDiv(budget, weight, Scale)' 'budget*weight/Scale'
broken rewards.Blend 'equal/members' equal
broken rewards.Blend 'equal/members + ' ''
broken rewards.Blend 'budget-equal' budget
broken rewards.Blend ' + MulDiv(budget-equal, contribution, total)' ''
broken rewards.Blend 'MulDiv(budget-equal, contribution, total)' '(budget-equal)*contribution/total'
broken rewards.Share Power22 Power16
broken rewards.Share Power22 Power32
broken rewards.Share 'Blend(budget, Power22(balance, target), members, contribution, total)' 'Blend(budget, Power22(balance, target), members, 0, total)'
without rewards.Allocation 'weight <= Scale' 'index < members' 'before <= total' 'points <= total-before'
broken rewards.Allocation 'weight <= Scale' 'weight < Scale'
broken rewards.Allocation 'before <= total' 'before < total'
broken rewards.Allocation 'points <= total-before' 'points < total-before'
broken rewards.Allocation 'points <= total-before' 'points <= total'
broken rewards.Allocation 'total > 0' true
broken rewards.Allocation 'total > 0' false
broken rewards.Allocation 'MulDiv(budget, weight, Scale)' 'budget*weight/Scale'
broken rewards.Allocation 'index < equal%members' true
broken rewards.Allocation 'index < equal%members' false
broken rewards.Allocation 'index < equal%members' 'index <= equal%members'
broken rewards.Allocation 'amount++' 'amount += 2'
broken rewards.Allocation 'total == 0' false
broken rewards.Allocation 'budget - equal' budget
broken rewards.Allocation 'MulDiv(pool, before+points, total)' 'MulDiv(pool, points, total)'
broken rewards.Allocation ' - MulDiv(pool, before, total)' ''
broken rewards.Allocation 'MulDiv(pool, before+points, total) - MulDiv(pool, before, total)' 'MulDiv(pool, points, total)'
broken rewards.Allocation 'amount + part' part
broken rewards.Allocation 'amount + part' 'amount + part - part'

# The example contracts. The checks of a call are often in a function of their own.
# Then the text is there, and the method named is the one whose test complains.
# The methods that only pass their arguments on have one copy, with a constant.

# The contingent purchase
without acquisition.Create 'needed > 0' 'needed <= size' 'size <= 64' 'rounds >= notice' 'contingent.Terms(purchase, refund, ceiling)' 'deadline <= global.Round+10_000_000'
broken acquisition.Create 'rounds >= notice' 'rounds > notice+4'
broken acquisition.Create 'start = opening' 'start = opening + 1'
broken acquisition.Create 'opening + rounds' 'opening + rounds + 1'
broken acquisition.Claim 'contingent.Reserve(needed, purchase, refund)' 'contingent.Reserve(needed, purchase, refund) + 1' Create
broken acquisition.FailureReserve 'return contingent.FailureReserve(needed, refund)' 'return 1'
broken acquisition.Reserve 'return contingent.Reserve(needed, purchase, refund)' 'return 1'
without acquisition.EnrollOwner 'txn.Sender == app.Creator' 'registered < owners' 'who != Zero()' 'global.Round+notice <= start'
broken acquisition.EnrollOwner '!positions.Exists(who)' '!positions.Exists(who) || true'
broken acquisition.EnrollOwner 'global.Round+notice <= start' 'global.Round+notice < start'
broken acquisition.EnrollOwner 'global.Round+notice <= start' 'global.Round+notice <= start+1'
broken acquisition.EnrollOwner 'global.Round+notice <= start' 'global.Round <= start'
broken acquisition.EnrollOwner 'registered++' ''
# Without a box the slot is zero.
broken acquisition.Accept 'ok && owner == id' '(ok || true) && owner == id' checkOwner
broken acquisition.Accept 'ok && owner == id' 'ok && (owner == id || true)' checkOwner
without acquisition.Accept 'closed == 0' 'registered == owners' 'global.Round >= start' 'global.Round < deadline'
broken acquisition.Accept 'global.Round >= start' 'global.Round > start'
broken acquisition.Accept 'global.Round < deadline' 'global.Round <= deadline'
broken acquisition.Accept 'checkOwner(owner)' ''
without acquisition.Finalize 'closed == 0' 'success || global.Round >= deadline'
broken acquisition.Finalize 'success || ' ''
broken acquisition.Finalize 'global.Round >= deadline' 'global.Round+1 >= deadline'
broken acquisition.Finalize 'global.Round >= deadline' 'global.Round > deadline'
broken acquisition.Finalize 'closed = 1' ''
broken acquisition.Claim 'checkOwner(owner)' ''
broken acquisition.Claim 'closed == 1' 'closed <= 1'
broken acquisition.Claim 'reserveLeft -= amount' ''
broken acquisition.Claim 'claimed = next' 'claimed = claimed + 0*next'
without acquisition.Release 'closed == 1'
broken acquisition.Release 'Assert(ok' 'Assert(ok || true'
broken acquisition.Release 'accepted&bit == claimed&bit' 'accepted&bit == claimed&bit || true'
broken acquisition.Release '1 << id' '1 << (0*id)'
broken acquisition.Release 'delete(positions, who)' ''
broken acquisition.Release 'registered--' ''
without acquisition.Destroy 'txn.Sender == app.Creator' 'registered == 0'
broken acquisition.Destroy 'CloseRemainderTo: app.Creator, ' ''

# The crowdfunding campaign. The ledger keeps an account with an application from
# closing, so the payment of the creator in Open cannot have a close field. A call
# with a payment before it in a group of two is always the second transaction.
# Settle checks a plan that Open has checked, so its Verify never fails.
for method in Create Check Settle Refund Retire Destroy; do broken "campaign.$method" 'cleanCall()' ''; done
broken campaign.Open 'end = 0' 'end = 1' Create
broken campaign.Check 'fairshare.Verify(proposal)' '!fairshare.Verify(proposal)'
for method in Open PledgeFor; do
  broken "campaign.$method" 'cleanCall()' '' payment
  broken "campaign.$method" 'global.GroupSize == 2' true payment
  broken "campaign.$method" 'to == app.Address' true payment
  broken "campaign.$method" 'paid == amount' true payment
  broken "campaign.$method" 'paid == amount' 'paid >= amount' payment
  broken "campaign.$method" 'rekey == Zero()' true payment
done
broken campaign.Open 'paid == amount' 'paid <= amount' payment
broken campaign.PledgeFor 'closeTo == Zero()' true payment
for i in a b c; do
  broken campaign.Open "$i != Zero()" true roster
  broken campaign.Open "$i != app.Address" true roster
  for j in x y z; do broken campaign.Open "$i != $j" true; done
done
for pair in 'a != b' 'a != c' 'b != c'; do broken campaign.Open "$pair" true roster; done
broken campaign.Open 'Encode(a) + Encode(b)' 'Encode(b) + Encode(a)' roster
without campaign.Open 'txn.Sender == app.Creator' 'end == 0' 'pledgeEnd > global.Round+4' 'deadline <= global.Round+1_000_000' 'seed.Sender == txn.Sender' 'fairshare.Verify(proposal)'
broken campaign.Open 'pledgeEnd > global.Round+4' 'pledgeEnd >= global.Round+4'
broken campaign.Open 'pledgeEnd > global.Round+4' 'pledgeEnd > global.Round+5'
broken campaign.Open 'deadline <= global.Round+1_000_000' 'deadline < global.Round+1_000_000'
broken campaign.Open 'deadline <= global.Round+1_000_000' 'deadline <= global.Round+1_000_001'
broken campaign.Open 'cutoff = pledgeEnd' 'cutoff = pledgeEnd + 1'
broken campaign.Open 'end = deadline' 'end = deadline + 1'
broken campaign.Open 'roster(x, y, z)' 'roster(a, b, c)'
broken campaign.Pledge 'p.Sender == txn.Sender' true
broken campaign.PledgeFor 'txn.Fee == 0' true
broken campaign.PledgeFor 'p.Sender != txn.Sender' true
broken campaign.PledgeFor 'slot < places' true credit
broken campaign.PledgeFor 'global.Round < cutoff' true credit
broken campaign.PledgeFor 'global.Round < cutoff' 'global.Round <= cutoff' credit
broken campaign.Pledge 'global.Round < cutoff' 'global.Round+1 < cutoff' credit
broken campaign.PledgeFor 'digest == expected' true credit
broken campaign.PledgeFor 'funded&bit == 0' true credit
broken campaign.PledgeFor 'Extract(donors, slot*32, 32) == Encode(payer)' true credit
broken campaign.Pledge '1 << slot' '1 << (0*slot)' credit
broken campaign.Pledge 'funded |= bit' 'funded = bit' credit
broken campaign.Pledge 'unit*ExtractUint64(plan, slot*8)' unit credit
without campaign.Settle 'global.Round < end' 'funded == all' 'settled == 0' 'expected == digest'
broken campaign.Settle 'global.Round < end' 'global.Round <= end'
broken campaign.Settle 'global.Round < end' 'global.Round+1 < end'
broken campaign.Settle 'settled = 1' ''
broken campaign.Settle 'if units > 0' 'if units >= 0' send
broken campaign.Settle 'unit * units' 'unit' send
broken campaign.Settle 'projects[:32]' 'projects[32:64]'
broken campaign.Settle 'projects[64:96]' 'projects[32:64]'
broken campaign.Settle 'ExtractUint64(book, 24)' 'ExtractUint64(book, 0)'
broken campaign.Settle 'ExtractUint64(book, 32)' 'ExtractUint64(book, 24)'
broken campaign.Settle 'ExtractUint64(book, 40)' 'ExtractUint64(book, 32)'
without campaign.Refund 'end > 0' 'global.Round >= end' 'settled == 0' 'slot < places' 'funded&bit != 0'
broken campaign.Refund 'global.Round >= end' 'global.Round+1 >= end'
broken campaign.Refund 'funded -= bit' ''
broken campaign.Refund 'Extract(donors, slot*32, 32)' 'Encode(txn.Sender)'
broken campaign.Refund 'ExtractUint64(plan, slot*8)' 'ExtractUint64(plan, 0)'
without campaign.Retire 'end > 0' 'settled == 1' '(settled == 1 || (global.Round >= end && funded == 0))' 'global.Round >= end' 'funded == 0' 'Balance(app.Address) > 0'
broken campaign.Destroy 'retired = 1' '' Retire
broken campaign.Retire 'closeBalance()' ''
broken campaign.Retire 'CloseRemainderTo: app.Creator' 'CloseRemainderTo: txn.Sender' closeBalance
without campaign.Destroy 'txn.Sender == app.Creator' 'retired == 1'
broken campaign.Destroy 'Balance(app.Address) > 0' false
broken campaign.Destroy 'Balance(app.Address) > 0' true

# The election
broken challenge.Droop 'return quota.Droop(supporters, voters, seats, size)' 'return true'
broken challenge.Supports 'return quota.Supports(ballot, winners, proposal)' 'return true'
broken challenge.AddSupport 'return quota.AddSupport(seen, eligible, voter, ballot, winners, proposal)' 'return 1'
broken challenge.Blocks 'return quota.Blocks(seen, eligible, winners, proposal)' 'return true'
without challenge.Election 'txn.Sender == app.Creator' 'end == 0' 'rounds > 0' 'a != Zero()' 'b != Zero()' 'c != Zero()' 'a != b' 'a != c' 'b != c'
broken challenge.Vote 'Encode(a) + Encode(b)' 'Encode(b) + Encode(a)' Election
broken challenge.Vote 'projects = universe' 'projects = universe | 16' Election
broken challenge.Election 'global.Round + rounds + 1' 'global.Round + rounds'
without challenge.Vote 'global.Round < end' 'ballot&projects == ballot' 'slot < places' 'Extract(roster, slot*32, 32) == Encode(txn.Sender)' 'voted&bit == 0'
broken challenge.Vote 'global.Round < end' 'global.Round <= end'
broken challenge.Vote 'voted |= bit' ''
broken challenge.Challenge 'Replace(ballots, 8*slot, Itob(ballot))' 'Replace(ballots, 0, Itob(ballot))' Vote
without challenge.Select 'txn.Sender == app.Creator' 'end > 0' 'global.Round >= end' 'selected == 0' 'one < 64' 'two < 64' 'one != two' 'winners&projects == winners'
broken challenge.Select 'global.Round >= end' 'global.Round+1 >= end'
broken challenge.Select '1<<one | 1<<two' '1 << two'
broken challenge.Select 'selected = winners' ''
without challenge.Challenge 'selected > 0' 'proposal&projects == proposal' 'quota.Supports(ExtractUint64(ballots, 8*i), selected, proposal)'
broken challenge.Challenge '8*i' '0*i'
broken challenge.Challenge 'seen |= 1 << i' 'seen = 1 << i'
broken challenge.Challenge 'quota.Blocks(seen, all, selected, proposal)' 'quota.Blocks(seen, 3, selected, proposal)'

# The debts
broken clearing.Triangle 'netting.Cycle3(ab, bc, ca)' ab
broken clearing.Square 'netting.Cycle4(ab, bc, cd, da)' ab
broken clearing.Octagon 'netting.Cycle8(ab, bc, cd, de, ef, fg, gh, ha)' ha
broken clearing.Settle 'netting.Settle(parties, debts)' debts
broken clearing.Verify 'return netting.Verify(parties, debts, residuals)' 'return true'
without clearing.Bind 'txn.Sender == app.Creator' 'revision == 0' 'id > 0' 'ab > 0' 'bc > 0' 'ca > 0' 'a != Zero()' 'b != Zero()' 'c != Zero()' 'a != b' 'a != c' 'b != c'
broken clearing.Consent 'Encode(a) + Encode(b)' 'Encode(b) + Encode(a)' Bind
without clearing.Consent 'revision > 0' 'id == revision' 'ab == first' 'bc == second' 'ca == third' 'slot < owners' 'Extract(roster, slot*32, 32) == Encode(txn.Sender)' 'approvals&bit == 0'
broken clearing.Consent 'approvals |= bit' ''
broken clearing.Consent 'approvals != all' false
broken clearing.Consent 'approvals != all' 'approvals < 3'
broken clearing.Consent 'first = ab - offset' ''
broken clearing.Consent 'second = bc - offset' ''
broken clearing.Consent 'third = ca - offset' ''

# The pool. Both trades have the same text, so each has its own copies.
broken pool.Active 'return reserves.Active(total, num, den)' 'return total'
broken pool.Open 'return reserves.Open(tx, ty, ax, ay, prev, round, num, den)' 'return ax, ay'
broken pool.Quote 'return reserves.Quote(ax, ay, amount)' 'return ay'
broken pool.Swap 'return reserves.Swap(tx, ty, ax, ay, amount, least)' 'return tx, ty, ax, ay, amount'
for method in Trade TradeBack; do
  without "pool.$method" 'txn.Sender == app.Creator' 'least > 0' 'x > 0'
  broken "pool.$method" 'last, global.Round, 1, 4' 'last, global.Round, 1, 2'
done
for left in '_, y, a, b' 'x, _, a, b' 'x, y, _, b' 'x, y, a, _'; do broken pool.Trade 'x, y, a, b, out =' "$left, out ="; done
for left in '_, x, b, a' 'y, _, b, a' 'y, x, _, a' 'y, x, b, _'; do broken pool.TradeBack 'y, x, b, a, out =' "$left, out ="; done
broken pool.Trade 'last = global.Round' ''
broken pool.Trade 'last, global.Round, 1, 4' '0, global.Round, 1, 4'
broken pool.TradeBack 'last, global.Round, 1, 4' '0, global.Round, 1, 4'
broken pool.TradeBack 'reserves.Swap(y, x, ay, ax, amount, least)' 'reserves.Swap(x, y, ax, ay, amount, least)'
without pool.Retire 'txn.Sender == app.Creator' 'x > 0'
broken pool.Retire 'return rx, ry' 'return ry, rx'
broken pool.Retire 'x = 0' ''

# The orders. A fill of this schedule is never zero, since a capacity is at least two.
broken quotes.Greedy 'return matching.Greedy(a, b)' 'return b'
broken quotes.Fractional 'return matching.Fractional(a, b, capacity)' 'return a'
broken quotes.Verify 'return matching.Verify(a, b, capacity, fill)' 'return true'
broken quotes.Residual 'return matching.Residual(a, b, fill)' 'return a - fill, b'
without quotes.Schedule 'txn.Sender == app.Creator' 'size == 0' 'capacity >= 2' 'a != Zero()' 'b != Zero()' 'x != Zero()' 'y != Zero()' 'a != b' 'a != x' 'a != y' 'b != x' 'b != y' 'x != y'
broken quotes.Authorize 'Encode(a) + Encode(b)' 'Encode(b) + Encode(a)' Schedule
for rest in remA remB remX remY; do broken quotes.Execute "$rest = capacity" "$rest = capacity - 1" Schedule; done
without quotes.Authorize 'size > 0' 'slot < owners' 'Extract(left+right, slot*32, 32) == Encode(txn.Sender)' 'ready&bit == 0'
broken quotes.Authorize 'ready |= bit' 'ready = bit'
without quotes.Execute 'size > 0' 'ready == all' 'sequence == step' 'step < 3'
broken quotes.Execute 'ready == all' 'ready >= 7'
broken quotes.Execute 'step == 1' false
broken quotes.Execute 'step == 2' false
broken quotes.Execute 'remB = u' 'remA = u'
broken quotes.Execute 'remA = u' ''
broken quotes.Execute 'remY = v' 'remX = v'
broken quotes.Execute 'remX = v' ''
broken quotes.Execute 'step++' ''

# The treasury
for power in 2 4 8 16 22 32; do broken "treasury.Power$power" "return rewards.Power$power(balance, target)" 'return rewards.Scale + 1'; done
broken treasury.Blend 'return rewards.Blend(budget, weight, members, contribution, total)' 'return budget'
broken treasury.Share 'return rewards.Share(balance, target, budget, members, contribution, total)' 'return budget'
without treasury.Snapshot 'txn.Sender == app.Creator' 'pot == 0' 'budget > 0' 'budget <= balance' 'a != Zero()' 'b != Zero()' 'c != Zero()' 'a != b' 'a != c' 'b != c'
broken treasury.Collect 'Encode(a) + Encode(b)' 'Encode(b) + Encode(a)' Snapshot
broken treasury.Collect 'rewards.Power22(balance, target)' 'rewards.Power2(balance, target)' Snapshot
broken treasury.Collect 'Itob(p+q) + Itob(p+q+r)' 'Itob(p+q+r) + Itob(p+q+r)' Snapshot
without treasury.Collect 'pot > 0' 'slot < places' 'Extract(roster, slot*32, 32) == Encode(txn.Sender)' 'claimed&bit == 0'
broken treasury.Collect 'remaining -= amount' ''
broken treasury.Collect 'claimed |= bit' 'claimed = bit'
broken treasury.Collect 'claimed |= bit' ''

# shellcheck source=copies.sh
source ./copies.sh
