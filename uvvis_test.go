package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUVVisIntegrationAndMissingStrength(t *testing.T) {
	strength, zero := .5, 0.0
	wavelength4, wavelength5 := 309.960496083, 247.9683968664
	r, err := simulateUVVis([]ExcitedRoot{
		{Root: 1, Kind: "S", EV: 4, OscillatorStrength: &strength, WavelengthNM: &wavelength4},
		{Root: 2, Kind: "S", EV: 5, OscillatorStrength: &zero, WavelengthNM: &wavelength5},
		{Root: 3, Kind: "S", EV: 5},
		{Root: 4, Kind: "S", EV: 5, OscillatorStrength: &strength, WavelengthNM: &wavelength4},
		{Root: 1, Kind: "T", EV: 4, OscillatorStrength: &strength, WavelengthNM: &wavelength4},
	}, .2)
	if err != nil || len(r.Lines) != 2 || r.Missing != 2 || r.Lines[1].OscillatorStrength != 0 {
		t.Fatal(r.Lines, r.Missing, err)
	}
	area := 0.0
	for i := 1; i < len(r.Points); i++ {
		a, b := r.Points[i-1], r.Points[i]
		area += (b.EnergyEV - a.EnergyEV) * (a.IntensityPerEV + b.IntensityPerEV) / 2
	}
	if math.Abs(area-.5) > 1e-6 {
		t.Fatal(area)
	}
	if _, err := simulateUVVis(nil, .2); err == nil {
		t.Fatal("missing oscillator strengths produced a spectrum")
	}
}

func TestUVVisPublicBenzeneOUT(t *testing.T) {
	root := os.Getenv("ORCA_REAL_GOLDEN_DIR")
	if root == "" {
		t.Skip("set ORCA_REAL_GOLDEN_DIR to independently pinned real ORCA outputs")
	}
	out, err := os.Open(filepath.Join(root, "public-6.1.1", "benzene-opt-vex.out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	a, err := ParseOrcaOutput(out, "benzene-opt-vex.out", "! B3LYP def2-SVP TightSCF\n")
	if err != nil || !strings.HasPrefix(a.EngineVersion, "6.1.1") {
		t.Fatal(a.EngineVersion, err)
	}
	r, err := simulateUVVis(a.Roots, .2)
	if err != nil || len(r.Lines) != 5 || r.Missing != 0 {
		t.Fatal(r.Lines, r.Missing, err)
	}
	if math.Abs(r.Lines[1].OscillatorStrength-0.000000103) > 1e-12 || math.Abs(r.Lines[1].WavelengthNM-191.7) > .15 {
		t.Fatal(r.Lines[1])
	}
}
