// Package claims keeps what a contract owes to its users until they fetch it, and
// remembers which entries of a list are used up. It checks no caller and moves
// nothing. See README.md in this directory. Tested, not audited.
//
//tealgo:package
package claims

import "tealgo/ledger"

// Prefix begins the names of all boxes of this package. The contract must not
// use it for boxes of its own.
const Prefix = "claims_"

// PageSize is how many entries of a list share one box.
const PageSize = 2048

type claimsDebt struct {
	Asset uint64
	Who   address
}

type claimsPage struct{ List, Page uint64 }

var (
	claimsOwed   = BoxMap[claimsDebt, uint64](Prefix + "o")
	claimsTotals = BoxMap[uint64, uint64](Prefix + "t")
	claimsDone   = BoxMap[claimsPage, [PageSize]bool](Prefix + "d")
)

// What the boxes add to the minimum balance of the application, in microAlgos.
const (
	DebtBalance  uint64 = 2_500 + 400*(len(Prefix)+1+SizeOf[claimsDebt]()+8)
	TotalBalance uint64 = 2_500 + 400*(len(Prefix)+1+8+8)
	PageBalance  uint64 = 2_500 + 400*(len(Prefix)+1+SizeOf[claimsPage]()+PageSize/8)
)

var (
	ErrFull    = errors.New("more owed than a uint64 can hold")
	ErrNothing = errors.New("nothing is owed")
	ErrUsed    = errors.New("claimed already")
)

// Owe adds to what the account can take. Asset 0 stands for Algos.
func Owe(id uint64, who address, amount uint64) {
	if amount == 0 {
		return // no box for nothing
	}
	total := claimsTotals.GetOr(id, 0)
	Assert(amount <= ^uint64(0)-total, ErrFull)
	claimsTotals[id] = total + amount
	debt := claimsDebt{Asset: id, Who: who}
	claimsOwed[debt] = claimsOwed.GetOr(debt, 0) + amount
}

// Take forgets the debt and returns it. The contract sends it after that.
func Take(id uint64, who address) uint64 {
	debt := claimsDebt{Asset: id, Who: who}
	amount, known := claimsOwed[debt]
	Assert(known, ErrNothing)
	delete(claimsOwed, debt)
	rest := claimsTotals[id] - amount
	if rest == 0 {
		delete(claimsTotals, id)
	} else {
		claimsTotals[id] = rest
	}
	return amount
}

// Owed is what the account can take.
func Owed(id uint64, who address) uint64 {
	return claimsOwed.GetOr(claimsDebt{Asset: id, Who: who}, 0)
}

// Total is what all accounts together can take.
func Total(id uint64) uint64 { return claimsTotals.GetOr(id, 0) }

// Free is what the application holds beyond the debts of this package, for Algos
// also beyond its minimum balance of now. It is 0 if it holds less. It knows
// nothing else: not what another package or the contract itself owes, and not the
// Algos for boxes that are still to come. Subtract these, see README.md.
func Free(id uint64) uint64 {
	var has uint64
	if id == 0 {
		has = ledger.Spendable(app.Address)
	} else if units, joined := Holding(app.Address, id, AssetBalance); joined {
		has = units
	}
	return has - min(has, Total(id))
}

// Once uses up an entry of a list and fails if it was used before.
func Once(list, index uint64) {
	page := claimsPage{List: list, Page: index / PageSize}
	_ = claimsDone.Create(page)
	Assert(!claimsDone.Part(page)[index%PageSize], ErrUsed)
	claimsDone.Part(page)[index%PageSize] = true
}

// Used tells whether an entry is used up.
func Used(list, index uint64) bool {
	page := claimsPage{List: list, Page: index / PageSize}
	return claimsDone.Exists(page) && claimsDone.Part(page)[index%PageSize]
}

// Forget deletes the box of one page, so its entries can be used again. Call it
// only when the list itself is no longer accepted.
func Forget(list, page uint64) {
	_ = claimsDone.Delete(claimsPage{List: list, Page: page})
}
