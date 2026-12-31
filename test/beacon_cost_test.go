package test

import (
	"testing"

	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

// TestBeaconCost keeps the table of the README true. The beacon is the stand-in,
// whose own units are taken off.
func TestBeaconCost(t *testing.T) {
	table := costs{}
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		s := newSource(t, n, version)
		a := create(t, n, version, "beacon/testdata/library.go", 1_000_000)
		table.add(version, "Bytes of the test contract with all functions", uint64(len(a.Files["approval.bin"])))
		run := func(name, method string, off uint64, args ...any) any {
			t.Helper()
			p := a.params(t, [][]byte{drawBox(1)}, method, args...)
			p.ForeignApps = []uint64{s.ID}
			p.SuggestedParams.Fee = types.MicroAlgos(2000)
			table.add(version, name, a.units(t, p)-off)
			got, text := a.asks(t, s, a.from, 2000, [][]byte{drawBox(1)}, method, args...)
			if text != "" {
				t.Fatal(text)
			}
			return got
		}
		round := run("`Fix`", "fix", 0, 1).(uint64)
		pass(t, n, round-n.Round(t))
		units := func(method string, round uint64) uint64 { // of the stand-in alone
			return s.units(t, s.params(t, nil, method, round, make([]byte, 16)))
		}
		run("`Draw`", "draw", units("must_get", round), s.ID, 1)
		a.call(t, [][]byte{drawBox(1)}, "fix", 1)
		if _, text := s.call(t, nil, "stop"); text != "" {
			t.Fatal(text)
		}
		pass(t, n, 1030)
		run("`Missed`", "missed", units("get", n.Round(t)-1010), s.ID, 1)
		run("`Renew`", "renew", units("get", n.Round(t)-1010), s.ID, 1)
		run("`Pick`", "pick", 0, make([]byte, 32), 0, 1000)
	})
	table.check(t, "beacon/README.md")
}
