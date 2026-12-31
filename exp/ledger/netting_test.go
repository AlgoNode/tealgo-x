package ledger

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/types"
	"tealgo.dev/x/exp"
)

func TestNetting(t *testing.T) {
	n := tealtest.Start(t)
	sender := n.Account(t, 200_000_000)
	a := newApplication(t, n, build(t, "netting"), sender)
	const hi = math.MaxUint64
	for _, v := range []struct {
		method  string
		amounts []uint64
	}{
		{"triangle", []uint64{90, 60, 80}},
		{"triangle", []uint64{60, 90, 80}},
		{"triangle", []uint64{90, 80, 60}},
		{"square", []uint64{hi, hi, hi, hi}},
		{"square", []uint64{5, 6, 7, 4}},
		{"octagon", []uint64{hi, 2, 3, 4, 5, 6, 7, 1}},
		{"octagon", []uint64{hi, 2, 3, 4, 5, 6, 7, 8}},
	} {
		who := []byte{0, 255, 1, 2, 3, 4, 5, 6}[:len(v.amounts)]
		var debts []byte
		var args []any
		for _, x := range v.amounts {
			debts = binary.BigEndian.AppendUint64(debts, x)
			args = append(args, x)
		}
		offset, want, ok := exp.NettingSettle(who, debts)
		if !ok {
			t.Fatal(v)
		}
		a.want(offset, 1000, v.method, args...)
		if got := octets(t, a.call(1000, "settle", who, debts)); !bytes.Equal(got, want) {
			a.wrong("settle", "want %x, got %x", want, got)
		}
		a.want(true, 1000, "verify", who, debts, want)
		want[len(want)-1] ^= 1
		a.want(false, 1000, "verify", who, debts, want)
		a.want(false, 1000, "verify", who, debts, want[:len(want)-1])
	}
	who := []byte{1, 2, 3}
	debts := bytes.Repeat([]byte{1}, 24)
	a.reject(1000, "settle", []byte{1, 2, 1}, debts)
	a.reject(1000, "settle", who, debts[:23])
	a.reject(1000, "settle", []byte{1, 2}, debts[:16])
	a.reject(1000, "settle", []byte{1, 2, 3, 4, 5}, bytes.Repeat([]byte{1}, 40))
	clear(debts[8:16])
	a.reject(1000, "settle", who, debts)
	a.reject(1000, "verify", who, debts, debts)

	parties := []crypto.Account{sender, n.Account(t, 5_000_000), n.Account(t, 5_000_000)}
	addr := [3]types.Address{parties[0].Address, parties[1].Address, parties[2].Address}
	bind := func(why string, addr [3]types.Address, id, ab, bc, ca uint64) {
		t.Helper()
		a.refuse(why, 1000, "bind", addr[0], addr[1], addr[2], id, ab, bc, ca)
	}
	stranger := a
	stranger.sender = parties[1]
	stranger.refuse("invalid revision", 1000, "bind", addr[0], addr[1], addr[2], 1, 90, 60, 80)
	bind("invalid revision", addr, 0, 90, 60, 80)
	bind("empty debt", addr, 1, 0, 60, 80)
	bind("empty debt", addr, 1, 90, 0, 80)
	bind("empty debt", addr, 1, 90, 60, 0)
	for i := range addr {
		bad := addr
		bad[i] = types.Address{}
		bind("invalid roster", bad, 1, 90, 60, 80)
		bad[i] = addr[(i+1)%3]
		bind("invalid roster", bad, 1, 90, 60, 80)
	}
	a.refuse("wrong debts", 1000, "consent", 0, 0, 0, 0, 0)
	a.call(1000, "bind", addr[0], addr[1], addr[2], 1, 90, 60, 80)
	bind("invalid revision", addr, 2, 90, 60, 80)
	a.refuse("wrong sender", 1000, "consent", 1, 1, 90, 60, 80)
	a.refuse("wrong sender", 1000, "consent", 3, 1, 90, 60, 80)
	a.refuse("wrong debts", 1000, "consent", 0, 2, 90, 60, 80)
	a.refuse("wrong debts", 1000, "consent", 0, 1, 91, 60, 80)
	a.refuse("wrong debts", 1000, "consent", 0, 1, 90, 61, 80)
	a.refuse("wrong debts", 1000, "consent", 0, 1, 90, 60, 81)
	for i := range parties {
		party := a
		party.sender = parties[i]
		want := uint64(0)
		if i == 2 {
			want = 60
		}
		party.want(want, 1000, "consent", uint64(i), 1, 90, 60, 80)
		if i < 2 {
			party.refuse("duplicate consent", 1000, "consent", uint64(i), 1, 90, 60, 80)
		}
		// All three debts change together, with the last consent.
		a.has("consent", "ab", 90-want)
		a.has("consent", "bc", 60-want)
		a.has("consent", "ca", 80-want)
	}
	a.refuse("wrong debts", 1000, "consent", 0, 1, 90, 60, 80)
	a.refuse("duplicate consent", 1000, "consent", 0, 1, 30, 0, 20)
}
