package main

import "testing"

func TestMolecularFormulaHillOrdering(t *testing.T) {
	for _, tc := range []struct{ xyz, want string }{
		{waterXYZ, "H2O"},
		{"5\ncomposition\nN 0 0 0\nH 1 0 0\nC 2 0 0\nO 3 0 0\nH 4 0 0\n", "CH2NO"},
		{"2\nmissing\nH 0 0 0\n", ""},
	} {
		if got := molecularFormula(tc.xyz); got != tc.want {
			t.Fatalf("got %q want %q", got, tc.want)
		}
	}
}
