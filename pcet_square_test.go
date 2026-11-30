package main

import (
	"math"
	"testing"
)

func TestPCETSquareIndependentArithmeticAndSpeciesBalance(t *testing.T) {
	zero, temp := 0, 298.15
	gibbs := [4]float64{-100, -99.7, -99.55, -99.6}
	var states [4]researchStateEvidence
	for i := range states {
		states[i] = researchStateEvidence{OrcaAnalysis: OrcaAnalysis{
			Settings: "! pbe0 def2-svp smd(water) opt freq", EngineVersion: "6.1.1", Normal: true, SCFConverged: true, Optimized: true,
			Charge: [4]int{0, 1, -1, 0}[i], Multiplicity: [4]int{1, 2, 1, 2}[i], Temperature: &temp, ImaginaryCount: &zero, Gibbs: &gibbs[i],
		}, Composition: map[string]int{"H": [4]int{2, 2, 1, 1}[i], "O": 1}, Electrons: [4]int{10, 9, 10, 9}[i]}
	}
	proton, electron, atom := -.44, -.025, -.30
	req := pcetSquareRequest{ProtonEh: &proton, ElectronEh: &electron, HydrogenAtomEh: &atom, StandardState: "1 M", ReservoirSource: "Independent arithmetic fixture"}
	r, err := pcetSquare(req, states)
	if err != nil {
		t.Fatal(err)
	}
	got := [8]float64{r.PT, r.ETAfterPT, r.ET, r.PTAfterET, r.CPET, r.Closure, *r.BDFE, r.PKa}
	want := [8]float64{.01, -.075, .275, -.34, -.065, 0, .1, 4.5996763641}
	for i := range got {
		if math.Abs(got[i]-want[i]) > 1e-7 {
			t.Fatalf("item %d got %.10f want %.10f", i, got[i], want[i])
		}
	}
	for _, corrupt := range []func(*researchStateEvidence){
		func(s *researchStateEvidence) { s.Composition = map[string]int{"O": 1} },
		func(s *researchStateEvidence) { s.Charge++ },
		func(s *researchStateEvidence) { s.Electrons++ },
		func(s *researchStateEvidence) { s.Multiplicity = 1 },
		func(s *researchStateEvidence) { s.Gibbs = nil },
		func(s *researchStateEvidence) { s.EngineVersion = "6.0.1" },
		func(s *researchStateEvidence) { t := 300.0; s.Temperature = &t },
	} {
		broken := states
		corrupt(&broken[3])
		if _, err := pcetSquare(req, broken); err == nil {
			t.Fatal("invalid PCET state accepted")
		}
	}
}
