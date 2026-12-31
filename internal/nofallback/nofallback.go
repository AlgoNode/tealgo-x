// Package nofallback is for the tests of this repository. A test that imports it
// fails where the compiler would write the direct translation of a program,
// because the optimized one failed its proof.
package nofallback

import "os"

// The name is compiler.Fallback, spelled out because the tests of that package
// need this one too.
func init() { os.Setenv("TEALGO_FALLBACK", "refuse") }
