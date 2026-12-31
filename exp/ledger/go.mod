module tealgo.dev/x/exp/ledger

go 1.27.0

require (
	github.com/AlgoNode/tealgo v0.0.0
	github.com/AlgoNode/tealgo/tealtest v0.0.0
	github.com/algorand/go-algorand-sdk/v2 v2.14.0
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/algorand/avm-abi v0.2.0 // indirect
	github.com/algorand/falcon v0.1.0 // indirect
	github.com/algorand/go-codec/codec v1.1.10 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	golang.org/x/crypto v0.55.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	tealgo.dev/x v0.0.0
)

replace tealgo.dev/x => ../..

replace github.com/AlgoNode/tealgo => ../../../tealgo

replace github.com/AlgoNode/tealgo/tealtest => ../../../tealgo/tealtest
