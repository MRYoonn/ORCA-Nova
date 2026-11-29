package main

import (
	"strings"
	"testing"
)

func TestOutputDiagnosisKeepsEvidenceAndIndependentConvergence(t *testing.T) {
	raw := "SCF CONVERGED AFTER 10 CYCLES\nUNRECOGNIZED OR DUPLICATED KEYWORD(S)\nMPI_ABORT: rank 0\nOUT OF MEMORY\nOUT OF MEMORY again\nTHE OPTIMIZATION HAS CONVERGED\n"
	a, err := ParseOrcaOutput(strings.NewReader(raw), "failed.out", "! M06-2X Opt\n")
	if err != nil || a.Normal || !a.SCFConverged || !a.Optimized {
		t.Fatalf("%+v %v", a, err)
	}
	if len(a.Diagnostics) != 3 || a.Diagnostics[0].Code != "input-keyword" || a.Diagnostics[0].Line != 2 || a.Diagnostics[2].Evidence != "OUT OF MEMORY" {
		t.Fatalf("%+v", a.Diagnostics)
	}
	if note := formatDiagnoses(a.Diagnostics); !strings.Contains(note, "OUT 2행") || !strings.Contains(note, "M062X") {
		t.Fatal(note)
	}
}
