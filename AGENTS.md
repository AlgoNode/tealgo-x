# tealgo-x for coding agents

Packages for TealGo contracts outside of the standard library. For the language read the [guide for agents](https://tealgo.dev/docs/agents/index.md) first.

**Nobody has audited this code, and the changelog of TealGo 0.9 does not cover it.** Say so in your answer when you use a package.

## Choose

1. Look into the [standard library](https://tealgo.dev/docs/stdlib/) first. `tealgo/access`, `tealgo/guard`, `tealgo/send` and `tealgo/ledger` are there.
2. Then take a curated package: [rewards](rewards/README.md), [beacon](beacon/README.md), [upgrade](upgrade/README.md), [claims](claims/README.md), [ratelimit](ratelimit/README.md). Read its page whole, above all "What can go wrong with money".
3. **Everything in [exp](exp/README.md) is an experiment.** Take it only if the task asks for that experiment, never for real money. `exp/rewards` is another package than `rewards`.

## Use a package in a contract

Run `tealgo get tealgo.dev/x/<package>` in the module of the contract, then `import "tealgo.dev/x/<package>"`. The [README](README.md#use-a-package) has a complete example that builds.

- The build says "only packages below ... can be imported, and those that tealgo get has copied" if you forgot the first step.
- Commit `_tealgo` and `tealgo.sum`. Never edit them. A changed copy fails the build. Change your contract instead.
- Do not use `go get` for a contract. It makes no copy in `_tealgo`, where the compiler looks.
- A package checks no caller and moves no money. Your contract needs the checks of the sender, the payment and the amount, and the transfer itself.
- Each package keeps boxes or global state under names of its own. Do not use its `Prefix`, and reserve the global state that its page names.
- Test your contract on a node, not only the package.

## Change this repository

- `go test ./...` at the root needs nothing else. The [other tests](README.md#tests) need the compiler in the directory `../tealgo` and a node.
- A new or changed function needs a test, and its broken copies in [mutants.sh](mutants.sh) or [exp/mutants.sh](exp/mutants.sh).
- The tests check the tables of costs of the curated packages. Measure again after a change.
- Curated packages never import from `exp`.
- The go command cannot build the packages, so a new one needs a line in the `ignore` block of `go.mod`.
