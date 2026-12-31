// Package royalty makes NFTs whose creators get a part of every sale. The holders
// cannot move them: each NFT is frozen for good, and only this contract, as its
// clawback, moves it, in a sale that pays the royalty.
//
// No contract can see what is paid outside of it. Two people who trust each other
// can agree on a low price here and pay the rest elsewhere.
//
//tealgo:app global=2,3
package royalty

import (
	"tealgo.dev/x/claims"
	"tealgo/access"
	"tealgo/guard"
	"tealgo/send"
)

const (
	parts    = 10_000 // the royalty is in parts of this
	offerBox = 2_500 + 400*(1+8+32+8)
	nft      = 100_000 // what an asset adds to the minimum balance

	debtBoxes = claims.DebtBalance + claims.TotalBalance
)

type offer struct {
	Seller address
	Price  uint64
}

var (
	rate     = Global[uint64]("rate")
	receiver = Global[address]("receiver")
	offers   = BoxMap[uint64, offer]("o")
)

// Create fixes the royalty and who gets it for good.
//
//tealgo:create
func Create(share uint64, to address) {
	Assert(share < parts, "nothing would be left for the seller")
	Assert(to != Zero(), "nobody would get the royalty")
	access.Start(txn.Sender)
	rate = share
	receiver = to
}

// Mint makes an NFT and keeps it. The application needs 0.1 Algos more for it. It
// must not take them from a royalty that is owed, or from the next sale.
//
//tealgo:method
func Mint(name, unit, url string) uint64 {
	access.OnlyOwner()
	Assert(spare() >= nft, "the application needs more Algos")
	itxn.Submit(itxn.AssetConfig{Total: 1, Decimals: 0, DefaultFrozen: true, Name: bytes(name), UnitName: bytes(unit), URL: bytes(url), Clawback: app.Address, Fee: 0})
	return InnerField(0, CreatedAssetID)
}

// ours needs an NFT of this contract, which makes no other assets. The ledger
// knows that. A box with the ID as its name would not do, because nobody knows the
// ID before the block of Mint, and the call has to name its boxes.
func ours(id uint64) {
	Assert(id > 255, "not ours") // a smaller number is a place in the list of the call
	maker, _ := AssetParam(id, AssetCreator)
	Assert(maker == app.Address, "not ours")
}

func move(id uint64, from, to address) {
	itxn.Submit(itxn.AssetTransfer{Asset: id, AssetSender: from, Receiver: to, Amount: 1, Fee: 0})
}

// Deliver hands out an NFT that the contract holds: a new one, or one that its
// holder gave back by closing his holding to the contract. An offer that he left
// ends here, or it would hold again if he is the one who gets the NFT.
//
//tealgo:method
func Deliver(id uint64, to address) {
	access.OnlyOwner()
	ours(id)
	if old, open := offers[id]; open {
		delete(offers, id)
		// He paid for the box. If his account is gone, it cannot take so little.
		if Balance(old.Seller)+offerBox >= MinBalance(old.Seller) {
			send.Payment(old.Seller, offerBox, 0)
		}
	}
	move(id, app.Address, to)
}

// Offer sets a price. It costs the balance for a box, which comes back at the end
// of the offer. A new offer replaces the old one.
//
//tealgo:method
func Offer(id, price uint64, payment pay) {
	ours(id)
	Assert(price > 0, "no price")
	guard.Payment(payment, txn.Sender, app.Address, offerBox)
	holds(id, txn.Sender)
	if offers.Exists(id) {
		send.Payment(txn.Sender, offerBox, 0) // the box is there already
	}
	offers[id] = offer{Seller: txn.Sender, Price: price}
}

func holds(id uint64, who address) {
	units, _ := Holding(who, id, AssetBalance)
	Assert(units == 1, "the seller does not hold it")
}

//tealgo:method
func Withdraw(id uint64) {
	Assert(offers[id].Seller == txn.Sender, "not your offer")
	delete(offers, id)
	send.Payment(txn.Sender, offerBox, 0)
}

// Buy needs the exact price, so the seller cannot raise it in the last moment.
// The royalty is rounded down. It is owed and not sent, so that its receiver
// cannot hold up a sale. The application needs the balance for the two boxes of
// that debt, which Spare and Mint leave there.
//
//tealgo:method
func Buy(id uint64, payment pay) uint64 {
	o, open := offers[id]
	Assert(open, "no offer")
	guard.Payment(payment, txn.Sender, app.Address, o.Price)
	holds(id, o.Seller)
	delete(offers, id)
	royalty := MulDiv(o.Price, rate, parts)
	claims.Owe(0, receiver, royalty)
	move(id, o.Seller, txn.Sender)
	send.Payment(o.Seller, o.Price-royalty+offerBox, 0)
	return royalty
}

// Royalties sends the receiver what is owed. Anybody can call it.
//
//tealgo:method
func Royalties() uint64 {
	amount := claims.Take(0, receiver)
	send.Payment(receiver, amount, 0)
	return amount
}

// spare is what nothing needs. While no royalty is owed the boxes of a debt do not
// exist, so claims.Free counts the Algos for them as free. The next sale needs them.
func spare() uint64 {
	free := claims.Free(0)
	if claims.Total(0) == 0 {
		free -= min(free, debtBoxes)
	}
	return free
}

// Spare returns Algos that nothing needs to the owner.
//
//tealgo:method
func Spare() {
	access.OnlyOwner()
	send.Payment(txn.Sender, spare(), 0)
}

//tealgo:clear
func Clear() bool { return true }
