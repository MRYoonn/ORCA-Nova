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

func TestDiagnosticEvidenceForSpinAndImaginaryFrequency(t *testing.T) {
	raw := "Program Version 6.1.1\nExpectation value of <S**2> : 0.5000\nVIBRATIONAL FREQUENCIES\n 1: -123.4 cm**-1\n"
	a, err := ParseOrcaOutput(strings.NewReader(raw), "mode.out", "! PBE0 Opt Freq\n* xyzfile 0 1 molecule.xyz\n")
	if err != nil || a.EngineVersion != "6.1.1" || len(a.Diagnostics) != 2 || a.Diagnostics[0].Line != 2 || a.Diagnostics[1].Line != 4 {
		t.Fatalf("%+v %v", a.Diagnostics, err)
	}
}
