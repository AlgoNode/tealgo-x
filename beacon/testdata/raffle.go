// Package raffle sells tickets until a time and gives all of the money to one of
// them. Everybody can close it, draw and claim, for the right account. If the
// beacon has no value for the draw, everybody gets the money back.
//
//tealgo:app global=6,1
package raffle

import (
	"tealgo.dev/x/beacon"
	"tealgo/guard"
	"tealgo/send"
)

const draw = 0 // the only one of this contract

// A ticket pays for its own box and gets that back at the end.
const ticketBalance = 2_500 + 400*(1+8+32)

// The states in their order.
const (
	selling = iota
	closed
	drawn
	missed
	paid
)

var (
	source  = Global[uint64]("beacon")
	price   = Global[uint64]("price")
	until   = Global[uint64]("until")
	sold    = Global[uint64]("sold")
	left    = Global[uint64]("left") // tickets that still have a box
	state   = Global[uint64]("state")
	winner  = Global[address]("winner")
	tickets = BoxMap[uint64, address]("t")
)

// Create fixes all rules. The beacon is that of the network, see arcs.BeaconMainNet.
//
//tealgo:create
func Create(beaconID, ticketPrice, end uint64) {
	Assert(ticketPrice > 0 && end > global.LatestTimestamp, "bad rules")
	source = beaconID
	price = ticketPrice
	until = end
	sold = 0
	left = 0
	state = selling
}

// Buy gives the next ticket. Others can buy before it in the same block, and the
// number of the ticket is the name of its box. So the call should name the boxes of
// some more tickets than the next one, up to eight.
//
//tealgo:method
func Buy(payment pay) uint64 {
	Assert(global.LatestTimestamp < until, "too late")
	guard.Payment(payment, txn.Sender, app.Address, price+ticketBalance)
	ticket := sold
	tickets[ticket] = txn.Sender
	sold++
	left++
	return ticket
}

// Close ends the sale. The application needs beacon.DrawBalance for the draw.
//
//tealgo:method
//tealgo:allow open-change "only after the end, and the round of the draw follows from the time of the call, before its value is known"
func Close() uint64 {
	Assert(state == selling && global.LatestTimestamp >= until, "still open or closed already")
	Assert(sold > 0, "no tickets")
	state = closed
	return beacon.Fix(draw)
}

// Draw finds the winner and sends nothing, so an account that cannot be paid now
// does not hold up the draw.
//
//tealgo:method
//tealgo:allow open-change "the beacon and the fixed round decide who wins, not the caller"
func Draw() address {
	Assert(state == closed, "not closed or drawn already")
	value := beacon.Draw(source, draw)
	who := tickets[beacon.Pick(value, 0, sold)]
	winner = who
	state = drawn
	return who
}

// Miss gives the money back if the beacon has no value. Nobody can wait for that
// after a value that he does not like, since the winner can draw all that time.
//
//tealgo:method
//tealgo:allow open-change "only when the beacon has no value any more, and then everybody gets the money back"
func Miss() {
	Assert(state == closed, "not closed or drawn already")
	beacon.Drop(source, draw)
	state = missed
}

//tealgo:method
//tealgo:allow open-change "the prize goes to the winner, once, whoever calls"
func Claim() {
	Assert(state == drawn, "no winner or paid already")
	state = paid
	send.Payment(winner, price*sold, 0)
}

// Refund returns the balance for the box of a ticket after the draw, and its
// price too if the draw was missed.
//
//tealgo:method
func Refund(ticket uint64) {
	Assert(state >= drawn, "not drawn yet")
	amount := ticketBalance
	if state == missed {
		amount += price
	}
	who := tickets[ticket]
	delete(tickets, ticket)
	left--
	send.Payment(who, amount, 0)
}

// Delete is for the creator once nobody has money here.
//
//tealgo:bare call DeleteApplication
func Delete() {
	Assert(txn.Sender == app.Creator, "only the creator")
	Assert(left == 0, "tickets are left")
	Assert(state == paid || state == missed || sold == 0, "the prize is left")
	itxn.Submit(itxn.Payment{Receiver: txn.Sender, Amount: 0, CloseRemainderTo: txn.Sender, Fee: 0})
}

//tealgo:clear
func Clear() bool { return true }
