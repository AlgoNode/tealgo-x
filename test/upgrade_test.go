package test

import (
	"bytes"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AlgoNode/tealgo/compiler"
	"github.com/AlgoNode/tealgo/tealtest"
	"github.com/algorand/go-algorand-sdk/v2/crypto"
	"github.com/algorand/go-algorand-sdk/v2/transaction"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

// next are the programs and sizes of an update.
type next struct {
	approval, clear    []byte
	extra, ints, bytes uint64
}

func (x next) digest() [32]byte {
	return UpgradeDigest(x.approval, x.clear, x.extra, x.ints, x.bytes)
}

// filler is a valid program of exactly n bytes that approves, different for each
// seed. It pushes and pops constants of up to 2,096 bytes.
func filler(version, n int, seed byte) []byte {
	b := []byte{byte(version)}
	for len(b) < n-3 {
		rest := n - 3 - len(b)
		size := rest - 4
		if rest > 2100 {
			size = 2000
		} else if rest <= 130 {
			size = rest - 3 // its length takes one byte
		}
		b = append(binary.AppendUvarint(append(b, 0x80), uint64(size)), bytes.Repeat([]byte{seed}, size)...) // pushbytes
		b = append(b, 0x48)                                                                                  // pop
	}
	return append(b, 0x81, 1, 0x43) // pushint 1, return
}

func (a boxed) update(t testing.TB, from crypto.Account, x next) (transaction.ABIMethodResult, string) {
	t.Helper()
	a.from = from
	p := a.params(t, nil, "")
	p.OnComplete = types.UpdateApplicationOC
	p.ApprovalProgram, p.ClearProgram = x.approval, x.clear
	p.ExtraPages, p.GlobalSchema = uint32(x.extra), types.StateSchema{NumUint: x.ints, NumByteSlice: x.bytes}
	p.SuggestedParams.Fee = 5000
	r, err := a.Send(p)
	return r, refusal(t, err)
}

const longest = 3652 * 86_400

func event(signature string, parts ...[]byte) []byte {
	h := sha512.Sum512_256([]byte(signature))
	return append(h[:4:4], bytes.Join(parts, nil)...)
}

// TestUpgradeTimes runs random calls against the rules, with the seconds around
// each limit.
func TestUpgradeTimes(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		r := rand.New(rand.NewPCG(uint64(version), 1))
		clear := filler(version, 4, 0)
		open := func(delay, window uint64) boxed {
			a := create(t, n, version, "upgrade/testdata/library.go", 0)
			for _, row := range []struct {
				delay, window uint64
				want          string
			}{
				{0, window, "the delay and the window need at least one second"}, {delay, 0, "the delay and the window need at least one second"},
				{longest + 1, window, "the delay and the window can be ten years at most"}, {delay, longest + 1, "the delay and the window can be ten years at most"},
				{delay, window, ""}, {1, 1, "the delay is set already"},
			} {
				if _, text := a.call(t, nil, "start", row.delay, row.window); text != row.want {
					t.Fatalf("WRONG upgrade.Start: %q, want %q", text, row.want)
				}
			}
			if got, _ := a.call(t, nil, "rules"); !slices.Equal(got.([]any), []any{delay, window}) {
				t.Fatalf("WRONG upgrade.Rules: %v", got)
			}
			return a
		}
		open(longest, longest)
		const delay, window = 100, 40
		updates := 0
		a := open(delay, window)
		var announced *next
		var from uint64
		for step := range 150 {
			x := next{approval: filler(version, 200, byte(r.IntN(3))), clear: clear}
			now := n.Now(t)
			action := r.IntN(10)
			switch { // often go to one of the limits
			case announced != nil && action < 6:
				if at := from + []uint64{0, window + 1, 0, window, 0, 0}[action] - r.Uint64N(2); at > now {
					n.Until(t, at)
				}
				if r.IntN(4) > 0 {
					x = *announced
				}
				action = 0
			case action > 6:
				action = 1 + r.IntN(3)
			}
			now = n.Now(t)
			switch action {
			case 1:
				digest := x.digest()
				got, err := a.Send(a.params(t, nil, "announce", digest[:]))
				if err != nil {
					t.Fatal("WRONG upgrade.Announce: ", err)
				}
				announced, from = &x, now+delay
				want := event("UpgradeAnnounced(byte[32],uint64,uint64)", digest[:], be(from), be(from+window))
				if !bytes.Equal(got.TransactionInfo.Logs[0], want) {
					t.Fatalf("WRONG upgrade.Announce: event %x, want %x", got.TransactionInfo.Logs[0], want)
				}
			case 2:
				got, err := a.Send(a.params(t, nil, "cancel"))
				want := "no update is announced"
				if announced != nil {
					want = ""
				}
				if text := refusal(t, err); text != want {
					t.Fatalf("WRONG upgrade.Cancel: %q, want %q", text, want)
				}
				if announced != nil {
					digest := announced.digest()
					if want := event("UpgradeCancelled(byte[32])", digest[:]); !bytes.Equal(got.TransactionInfo.Logs[0], want) {
						t.Fatalf("WRONG upgrade.Cancel: event %x, want %x", got.TransactionInfo.Logs[0], want)
					}
				}
				announced = nil
			case 3:
				digest, at := []byte{}, uint64(0)
				if announced != nil {
					d := announced.digest()
					digest, at = d[:], from
				}
				got, _ := a.call(t, nil, "announced")
				if pair := got.([]any); !bytes.Equal(byteResult(pair[0]), digest) || pair[1] != at {
					t.Fatalf("WRONG upgrade.Announced: %v, want %x %d", got, digest, at)
				}
			default:
				want := ""
				switch {
				case announced == nil:
					want = "no update is announced"
				case now < from:
					want = "the update has to wait"
				case now > from+window:
					want = "the announcement is too old"
				case announced.digest() != x.digest():
					want = "another program than announced"
				}
				got, text := a.update(t, a.from, x)
				if text != want {
					t.Fatalf("WRONG upgrade.Check: %q, want %q at %d, allowed from %d", text, want, now, from)
				}
				if want == "" {
					digest := x.digest()
					if want := event("UpgradeDone(byte[32])", digest[:]); !bytes.Equal(got.TransactionInfo.Logs[0], want) {
						t.Fatalf("WRONG upgrade.Check: event %x, want %x", got.TransactionInfo.Logs[0], want)
					}
					if a.Global(t, "upgrade_digest") != nil || a.Global(t, "upgrade_from") != nil {
						t.Fatal("WRONG upgrade.Check: the announcement is still there")
					}
					updates++
					a, announced = open(delay, window), nil
				}
			}
			want := announced != nil && n.Now(t) <= from+window
			if got, text := a.call(t, nil, "pending"); got != want || text != "" {
				t.Fatalf("WRONG upgrade.Pending: %v %q, want %t at %d, allowed from %d", got, text, want, n.Now(t), from)
			}
			if step == 149 && updates < 5 {
				t.Fatalf("only %d updates", updates)
			}
		}
		b := create(t, n, version, "upgrade/testdata/library.go", 0)
		pending := func(want bool) {
			t.Helper()
			if got, text := b.call(t, nil, "pending"); got != want || text != "" {
				t.Fatalf("WRONG upgrade.Pending: %v %q, want %t", got, text, want)
			}
		}
		pending(false) // before Start
		b = open(delay, window)
		pending(false)
		if _, text := b.call(t, nil, "announce", make([]byte, 32)); text != "" {
			t.Fatal("WRONG upgrade.Announce: ", text)
		}
		at := n.Now(t)
		for _, row := range []struct {
			after uint64
			want  bool
		}{{0, true}, {delay, true}, {delay + window, true}, {delay + window + 1, false}} {
			if row.after > 0 {
				n.Until(t, at+row.after)
			}
			pending(row.want)
		}
		if _, text := a.call(t, nil, "announce", make([]byte, 31)); text != "a digest has 32 bytes" {
			t.Fatalf("WRONG upgrade.Announce: %q for 31 bytes", text)
		}
	})
}

// TestUpgradeDigest installs programs of several sizes, after everything that is
// nearly the same was refused.
func TestUpgradeDigest(t *testing.T) {
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		sizes := [][2]int{{4, 4}, {4096, 300}, {4097, 300}, {5000, 1100}, {300, 4500}}
		for i, size := range sizes {
			a := create(t, n, version, "upgrade/testdata/library.go", 0)
			x := next{approval: filler(version, size[0], 1), clear: filler(version, size[1], 2)}
			if len(x.approval) != size[0] || len(x.clear) != size[1] {
				t.Fatal("sizes ", len(x.approval), len(x.clear))
			}
			if i == 1 { // the update takes one page back and adds slots
				x.extra, x.ints, x.bytes = 2, 5, 6
			}
			digest := x.digest()
			for _, call := range [][]any{{"start", 5, 5}, {"announce", digest[:]}} {
				if _, text := a.call(t, nil, call[0].(string), call[1:]...); text != "" {
					t.Fatal("WRONG upgrade.Start: ", text)
				}
			}
			n.Until(t, n.Now(t)+5)
			end := func(b []byte) []byte { b = bytes.Clone(b); b[len(b)-2] = 2; return b } // approves with 2
			short := x.approval
			if len(x.clear) < len(short) {
				short = x.clear
			}
			near := []next{
				{approval: end(x.approval), clear: x.clear}, {approval: x.approval, clear: end(x.clear)},
				{approval: x.clear, clear: x.approval}, {approval: short, clear: short},
			}
			for i := range near {
				near[i].extra, near[i].ints, near[i].bytes = x.extra, x.ints, x.bytes
			}
			near = append(near, next{x.approval, x.clear, 3, x.ints, x.bytes}, next{x.approval, x.clear, max(x.extra, 2), x.ints + 1, x.bytes},
				next{x.approval, x.clear, max(x.extra, 2), x.ints, x.bytes + 1})
			for _, other := range near {
				if other.digest() == digest {
					continue // two programs of 4 bytes are the same
				}
				if _, text := a.update(t, a.from, other); text != "another program than announced" {
					t.Fatalf("WRONG upgrade.Digest: %q for another program, size %d", text, size)
				}
			}
			if _, text := a.update(t, a.from, x); text != "" {
				t.Fatalf("WRONG upgrade.Digest: %q for the program, size %d", text, size)
			}
		}
	})
}

// TestUpgradeVault updates the example with money in it, and once more from the
// new program.
func TestUpgradeVault(t *testing.T) {
	const week = 604_800
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		build := func(revision string) (*tealtest.Contract, next) {
			c := tealtest.BuildWith(t, module()+"/upgrade/testdata/vault.go", compiler.Options{AVM: version, Templates: map[string]string{"REVISION": revision}})
			return c, next{approval: c.Files["approval.bin"], clear: c.Files["clear.bin"]}
		}
		c, _ := build("1")
		owner, user, other := n.Account(t, 10_000_000), n.Account(t, 10_000_000), n.Account(t, 10_000_000)
		a := boxed{must[*tealtest.App](t)(n.Create(c, owner, "create")), user}
		n.Pay(t, a.Address(), 100_000)
		as := func(want string, from crypto.Account, method string, args ...any) any {
			t.Helper()
			a.from = from
			p := a.params(t, [][]byte{append([]byte("b"), from.Address[:]...)}, method, args...)
			p.SuggestedParams.Fee = 2000
			r, err := a.Send(p)
			if text := refusal(t, err); text != want {
				t.Fatalf("WRONG vault: %s is refused with %q, want %q", method, text, want)
			}
			return r.ReturnValue
		}
		update := func(want string, from crypto.Account, x next) {
			t.Helper()
			if _, text := a.update(t, from, x); text != want {
				t.Fatalf("WRONG vault: the update is refused with %q, want %q", text, want)
			}
		}
		pays := func(amount uint64) any { return n.Payment(t, user, a.Address(), amount) }
		const box = 2500 + 400*41
		if got := as("", user, "deposit", pays(1_000_000+box)); got != uint64(1_000_000) {
			t.Fatalf("WRONG vault: %v", got)
		}
		if got := as("", user, "deposit", pays(5)); got != uint64(1_000_005) {
			t.Fatalf("WRONG vault: %v", got)
		}
		as("wrong sender", other, "deposit", pays(1_000_000))

		for _, revision := range []string{"2", "3"} {
			c, x := build(revision)
			digest := x.digest()
			update("no update is announced", owner, x)
			as("only the owner", user, "announce", digest)
			as("", owner, "announce", digest)
			as("only the owner", user, "cancel")
			as("", owner, "cancel")
			update("no update is announced", owner, x)
			as("", owner, "announce", digest)
			n.Until(t, n.Now(t)+week-1)
			update("the update has to wait", owner, x)
			as("", other, "deposit", n.Payment(t, other, a.Address(), 100_000+box))
			if got := as("", other, "withdraw"); got != uint64(100_000+box) { // while the update is near
				t.Fatalf("WRONG vault: %v", got)
			}
			n.Until(t, n.Now(t)+1)
			update("only the owner", user, x)
			update("", owner, x)
			a.App = n.Attach(c, a.ID) // so that failures are explained with the new program
			if got := as("", user, "revision"); got != uint64(revision[0]-'0') {
				t.Fatalf("WRONG vault: revision %v, want %s", got, revision)
			}
		}
		before := n.Balance(t, user.Address)
		as("", user, "withdraw")
		if got := n.Balance(t, user.Address) - before; got != 1_000_005+box-2000 {
			t.Fatalf("WRONG vault: %d came back", got)
		}
	})
}

// TestUpgradeLimited has a thief with the key of the owner. He takes his own money
// in and out, so that nothing of a common limit is left for others, until his
// update is allowed. If the limit does not hold while an update waits, everybody
// leaves before.
func TestUpgradeLimited(t *testing.T) {
	const week, day, daily = 604_800, 86_400, 1_000_000
	const box, limit = 2500 + 400*41, 2500 + 400*(13+3+24)
	const guarded, always = "!upgrade.Pending()", "true"
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		// The usual combination is made from the example, by one change.
		const example = "upgrade/testdata/limited.go"
		m := compiler.ModuleOf("../" + example)
		naive := t.TempDir()
		file := filepath.Join(naive, m.File)
		for _, name := range []string{"upgrade", "ratelimit"} {
			if err := os.CopyFS(filepath.Join(naive, strings.TrimSuffix(m.File, example), name), os.DirFS("../"+name)); err != nil {
				t.Fatal(err)
			}
		}
		text := string(must[[]byte](t)(os.ReadFile(file)))
		if strings.Count(text, guarded) != 1 {
			t.Fatal("the example has another condition")
		}
		if err := errors.Join(os.WriteFile(filepath.Join(naive, "go.mod"), []byte("module "+m.Path+"\n"), 0o600),
			os.WriteFile(file, []byte(strings.Replace(text, guarded, always, 1)), 0o600)); err != nil {
			t.Fatal(err)
		}

		evil := next{approval: filler(version, 200, 1), clear: filler(version, 4, 0)}
		digest := evil.digest()
		type people struct {
			boxed
			thief, user crypto.Account
		}
		open := func(file string) people {
			c := tealtest.BuildWith(t, file, compiler.Options{AVM: version})
			p := people{thief: n.Account(t, 50_000_000), user: n.Account(t, 50_000_000)}
			p.boxed = boxed{must[*tealtest.App](t)(n.Create(c, p.thief, "create")), p.thief}
			n.Pay(t, p.Address(), 100_000+limit)
			return p
		}
		as := func(p people, want string, from crypto.Account, method string, args ...any) {
			t.Helper()
			p.from = from
			call := p.params(t, [][]byte{append([]byte("b"), from.Address[:]...), bucketBox("out")}, method, args...)
			call.SuggestedParams.Fee = 2000
			if _, err := p.Send(call); refusal(t, err) != want {
				t.Fatalf("WRONG limited: %s is refused with %q, want %q", method, refusal(t, err), want)
			}
		}
		pays := func(p people, from crypto.Account, amount uint64) any { return n.Payment(t, from, p.Address(), amount) }
		// attack runs until the update is allowed. The user tries to leave each time.
		attack := func(p people, refused string) {
			as(p, "", p.user, "deposit", pays(p, p.user, 5*daily+box))
			as(p, "", p.thief, "deposit", pays(p, p.thief, daily+1+box))
			as(p, "", p.thief, "withdraw", daily)
			as(p, "", p.thief, "announce", digest)
			from := n.Now(t) + week
			for n.Now(t) < from {
				as(p, refused, p.user, "withdraw", 1)
				n.Until(t, n.Now(t)+day)
				// In truth he does it in each block, with what has become free.
				as(p, "", p.thief, "deposit", pays(p, p.thief, daily))
				as(p, "", p.thief, "withdraw", daily)
			}
			as(p, refused, p.user, "withdraw", 1)
		}

		contains(t, "../upgrade/README.md", "../upgrade/testdata/limited.go", "\tif "+guarded+" { // everybody can leave before an update\n"+
			"\t\taccess.Running()\n\t\tratelimit.Use(out, amount, daily, ledger.Day)\n\t}\n")
		p := open(file)
		attack(p, "over the limit")
		if got := word(p.box(t, append([]byte("b"), p.user.Address[:]...))); got != 5*daily {
			t.Fatalf("WRONG limited: the user has %d", got)
		}
		if _, text := p.update(t, p.thief, evil); text != "" { // and all of that is his now
			t.Fatalf("WRONG limited: %q", text)
		}

		p = open(filepath.Join(module(), m.File))
		as(p, "", p.thief, "setPaused", true)
		as(p, "", p.user, "deposit", pays(p, p.user, 1+box))
		as(p, "the application is paused", p.user, "withdraw", 1)
		as(p, "", p.thief, "setPaused", false)
		as(p, "", p.user, "withdraw", 1)
		n.Until(t, n.Now(t)+day)
		attack(p, "")
		as(p, "", p.thief, "setPaused", true) // does not help him either
		has := 5*daily - uint64(8)
		as(p, "more than there is", p.user, "withdraw", has+1)
		before := n.Balance(t, p.user.Address)
		as(p, "", p.user, "withdraw", has)
		if got := n.Balance(t, p.user.Address) - before; got != has+box-2000 {
			t.Fatalf("WRONG limited: %d came back, want all", got)
		}
		as(p, "", p.thief, "setPaused", false)
		if _, text := p.update(t, p.user, evil); text != "only the owner" {
			t.Fatalf("WRONG limited: %q", text)
		}

		// The limit holds again once the update cannot come any more: after the window,
		// and after it was called off. An announcement alone lifts it.
		as(p, "", p.user, "deposit", pays(p, p.user, 5*daily+box))
		as(p, "wrong sender", p.user, "deposit", pays(p, p.thief, 5*daily))
		n.Until(t, n.Now(t)+day)
		as(p, "", p.user, "withdraw", daily+1)
		n.Until(t, n.Now(t)+1)
		if _, text := p.update(t, p.thief, evil); text != "the announcement is too old" {
			t.Fatalf("WRONG limited: %q", text)
		}
		as(p, "over the limit", p.user, "withdraw", daily+1)
		as(p, "", p.user, "withdraw", daily)
		as(p, "only the owner", p.user, "announce", digest)
		as(p, "", p.thief, "announce", digest)
		as(p, "", p.user, "withdraw", daily+1)
		as(p, "only the owner", p.user, "cancel")
		as(p, "", p.thief, "cancel")
		as(p, "over the limit", p.user, "withdraw", 1)
		as(p, "", p.thief, "announce", digest)
		n.Until(t, n.Now(t)+week)
		if _, text := p.update(t, p.thief, evil); text != "" {
			t.Fatalf("WRONG limited: %q", text)
		}
	})
}

func TestUpgradeCost(t *testing.T) {
	table := costs{}
	both(t, func(t *testing.T, n *tealtest.Node, version int) {
		a := create(t, n, version, "upgrade/testdata/library.go", 0)
		table.add(version, "Bytes of the test contract with all functions", uint64(len(a.Files["approval.bin"])))
		x := next{approval: filler(version, 4000, 1), clear: filler(version, 4, 2)}
		digest := x.digest()
		for _, call := range [][]any{{"start", 5, 5}, {"announce", digest[:]}, {"cancel"}, {"announce", digest[:]}} {
			method := call[0].(string)
			if len(table[version]) < 4 {
				table.add(version, "`"+strings.ToUpper(method[:1])+method[1:]+"`", a.units(t, a.params(t, nil, method, call[1:]...)))
			}
			if _, text := a.call(t, nil, method, call[1:]...); text != "" {
				t.Fatal(text)
			}
		}
		table.add(version, "`Pending`", a.units(t, a.params(t, nil, "pending")))
		n.Until(t, n.Now(t)+5)
		p := a.params(t, nil, "")
		p.OnComplete, p.ApprovalProgram, p.ClearProgram = types.UpdateApplicationOC, x.approval, x.clear
		table.add(version, "`Check` of a program of 4,000 bytes", a.units(t, p))
	})
	table.check(t, "upgrade/README.md")
}

// TestUpgradeReadme needs the function for the digest in the README, word for word.
func TestUpgradeReadme(t *testing.T) {
	code := string(must[[]byte](t)(os.ReadFile("upgrade_digest.go")))
	readme := string(must[[]byte](t)(os.ReadFile("../upgrade/README.md")))
	if at := strings.Index(code, "func UpgradeDigest"); !strings.Contains(readme, code[at:]) {
		t.Error("the README has another UpgradeDigest than upgrade_digest.go")
	}
}
