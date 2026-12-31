package main

import (
	"strings"
	"testing"
)

func TestPreflight(t *testing.T) {
	for _, tc := range []struct {
		args   string
		code   int
		output string
	}{
		{"3,0,0,10 2,2,0,0 1,0,1,0", 0, "Exact allocation in units: X=2 Y=1 Z=3"},
		{"1,1,0,0 1,0,1,0 1,1,1,0", 1, "no exact integer"},
		{"1,1,0,0 1,0,1,0 1,0,0,0", 1, "no exact integer"},
		{"0,1,0,0 1,0,1,0 1,1,1,0", 2, "invalid CL15"},
		{"1,1,0,0 1,0,1,11 1,1,1,0", 2, "invalid CL15"},
		{"1,1,0,0 1,0,1,0 1,1,1", 2, "donor 3"},
		{"1,1,0,0 -1,0,1,0 1,1,1,0", 2, "donor 2 field 1"},
		{"1,1,0,0 1,0,1,0", 2, "usage"},
	} {
		var out, diag strings.Builder
		code := run(strings.Fields(tc.args), &out, &diag)
		if code != tc.code || (code == 0 && (diag.Len() != 0 || out.String() != tc.output+"\n")) || (code != 0 && (out.Len() != 0 || !strings.Contains(diag.String(), tc.output))) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", tc.args, code, out.String(), diag.String())
		}
	}
}
