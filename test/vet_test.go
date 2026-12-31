package test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/AlgoNode/tealgo/compiler"
)

// TestVet needs the complete examples, which people copy, to be free of findings
// and hints of tealgo vet. What is meant for everybody says so with a reason.
func TestVet(t *testing.T) {
	forTests := []string{"library.go", "standin.go", "together.go"} // everybody can do everything there
	want := []string{"airdrop.go", "auction.go", "bank.go", "farm.go", "limited.go", "raffle.go", "royalty.go", "vault.go"}
	var found []string
	for _, pattern := range []string{"*/testdata/*.go", "examples/*.go"} {
		for _, file := range must[[]string](t)(filepath.Glob("../" + pattern)) {
			name := filepath.Base(file)
			if filepath.Dir(file) == "../exp/testdata" || slices.Contains(forTests, name) {
				continue // the experiments have tests of their own
			}
			found = append(found, name)
			src := must[[]byte](t)(os.ReadFile(file))
			for _, version := range []int{13, 14} {
				options := compiler.Options{AVM: version, Module: compiler.ModuleOf(file), Templates: map[string]string{}}
				if name == "vault.go" {
					options.Templates["REVISION"] = "1"
				}
				all, err := compiler.Vet(file, src, options)
				if err != nil {
					t.Fatal(file, err)
				}
				for _, f := range all {
					t.Errorf("%s: %v", file, f)
				}
			}
		}
	}
	if slices.Sort(found); !slices.Equal(found, want) {
		t.Errorf("the complete examples are %s, want %s", found, want)
	}
}
