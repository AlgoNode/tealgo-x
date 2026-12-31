# Examples · auction and royalties

Two complete contracts for NFTs. They are examples and not packages: what a sale needs differs from project to project, so copy one and change it. Both use [claims](../claims/README.md).

**Tested by us, not audited.** The changelog of TealGo 0.9 does not cover them.

## auction.go

An auction with rising bids for one NFT. 1,210 bytes on AVM 13 and 14.

1. The seller creates the application with the lowest bid and the end, calls `Setup` with 0.274 Algos for the boxes, and hands over the NFT with `Start`.
2. Anybody calls `Bid`. `Next` gives the lowest bid that counts, 5 percent above the last one, and the deposit of 0.0249 Algos that comes on top.
3. After the end anybody calls `Settle`. The winner fetches the NFT and his deposit with `Take`, and the seller the money. Without a bid the seller fetches the NFT.
4. When nobody is owed anything the seller deletes the application and gets the 0.274 Algos back.

- **Who is outbid fetches his money**, at any time and without an end. Nothing is sent to him in the bid of another one, since a transfer that fails would stop the auction.
- **Every bid pays for the box of its own debt.** Otherwise many bids could use up the Algos of the application, and the last bidder would win for lack of others.
- **A bid names the box for the debt of the bidder before it.** If somebody else is first in the same block, the bid fails and costs nothing. Make it again with the new account.
- **A bid in the last ten minutes moves the end** to ten minutes later, so that waiting for the last second does not help.
- `Setup` refuses an asset with a freeze or clawback address, which could take the NFT away in the auction.
- The seller can bid himself, with this or another account. No contract can prevent that.
- The seller cannot stop a running auction. If one outbid account never comes, the application stays, with its 0.274 Algos. The money of the seller is not concerned.

## royalty.go

NFTs that pay their creator in every sale. 1,174 bytes on AVM 13 and 14.

1. The owner creates the application with the royalty in parts of 10,000 and its receiver. Both are fixed for good.
2. `Mint` makes an NFT, and `Deliver` hands it to an account that has opted in.
3. The holder calls `Offer` with a price, and takes it back with `Withdraw`. Anybody can `Buy` for exactly that price. The NFT, the money for the seller and the royalty move in this one call.
4. Anybody calls `Royalties`, which sends the receiver what has come together.

- **The royalty holds because the NFT is frozen for good.** Its holder cannot send it, there is no freeze address that could change that, and only the contract moves it. An NFT that exists already and can be sent freely cannot be forced to pay.
- **What is paid outside is not seen.** Two people who trust each other can agree on a low price here.
- The holder can only give the NFT back, by closing his holding to the contract. The owner can then deliver it again. `Deliver` ends an offer that the holder left, so nobody can buy the NFT for a price of earlier times. The Algos for the box of that offer go back to him, or stay here if his account is closed by then.
- **Other markets do not know this contract.** ARC-18 describes a common interface for such royalties. This example does not follow it.
- The royalty is rounded down to a microAlgo. The contract owes it to the receiver, so that an account that cannot be paid does not hold up a sale.
- The owner puts in 0.1 Algos for the account of the application, 0.1 for each NFT, and once 0.037 for the debt to the receiver. `Spare` returns what is not needed.
- **The 0.037 stay in the contract, also while nothing is owed.** Without them a sale with a small royalty would fail, since it makes the two boxes of the debt. `claims.Free` cannot know that. So `Spare` keeps them back, and `Mint` refuses to use them, or a royalty that is owed, for the next NFT.
- **`Mint` needs no box with the new ID.** The ID of a new asset is known only in the block. A box with that ID as its name would have to be in the call before, and the call would fail each time that somebody else is first. So the contract keeps no list of its NFTs and asks the ledger who made an asset. It accepts only IDs above 255, because [a smaller number is a place in a list](https://tealgo.dev/docs/language/#ledger-reads).

## Tests

[The tests](../test/examples_test.go) run on a private node with the rules for AVM 13 and 14. After every call they compare the balance of every account, to the microAlgo and with the fees. The auctions have random bids, amounts and times, until the application is gone and nothing is left in it. The NFTs go from hand to hand at random prices. One comes back to the contract with an offer that is still open, and the owner takes out and mints as much as he can between the sales. [Broken copies](../mutants.sh) show that the tests notice mistakes.

```sh
cd test && go test -run Example .
```
