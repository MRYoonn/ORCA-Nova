package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRedoxDraftsValidateElectronicStates(t *testing.T) {
	input := redoxDraftRequest{Name: "우라실 시험", XYZ: acceptanceWater, Mode: "adiabatic", Functional: "M06-2X", Basis: "def2-SVP", Solvation: "SMD", Solvent: "water", Multiplicities: [3]int{1, 2, 2}}
	jobs, err := redoxDrafts(input)
	if err != nil || len(jobs) != 3 {
		t.Fatal(jobs, err)
	}
	for i, job := range jobs {
		inp := job.Files[1].Content
		if !strings.Contains(inp, "M062X def2-SVP TightSCF DEFGRID3 Opt Freq SMD(water)") || job.Files[0].Content != input.XYZ || !job.Stages[0].Opt {
			t.Fatal(inp)
		}
		state := []string{"0 1", "1 2", "-1 2"}[i]
		if !strings.Contains(inp, "xyzfile "+state+" ") {
			t.Fatal(inp)
		}
	}
	input.Multiplicities[2] = 1
	if _, err := redoxDrafts(input); err == nil {
		t.Fatal("invalid electron parity accepted")
	}
	input.Multiplicities[2] = 2
	input.Functional = "r2SCAN-3c"
	input.Mode = "vertical"
	jobs, err = redoxDrafts(input)
	if err != nil || jobs[0].Stages[0].Opt || strings.Contains(jobs[0].Files[1].Content, "def2-") {
		t.Fatal(jobs, err)
	}
}

func TestRedoxIndependentEnergyAndSign(t *testing.T) {
	base, oxidized, reduced := -75.0, -74.75, -75.2
	zero, temp, reference, experiment := 0, 298.15, 4.4, 2.0
	ref := researchStateEvidence{OrcaAnalysis: OrcaAnalysis{MolecularFormula: "H2O", EngineVersion: "6.1.1", Normal: true, SCFConverged: true,
		Optimized: true, Multiplicity: 1, Gibbs: &base, ImaginaryCount: &zero, Temperature: &temp, Settings: "! pbe0 def2-svp smd(water) opt freq\n"}, GeometryDigest: sha256.Sum256([]byte(acceptanceWater))}
	state := ref
	state.Multiplicity = 2
	state.Charge = 1
	state.Gibbs = &oxidized
	req := redoxAnalysisRequest{Mode: "adiabatic", Direction: "oxidation", Electrode: "SHE", ReferenceSource: "Independent arithmetic fixture", StandardState: "1 M", AbsoluteReferenceV: &reference, ExperimentalV: &experiment}
	close := func(got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-9 {
			t.Fatalf("got %.12f want %.12f", got, want)
		}
	}
	r, err := redoxEnergy(req, ref, state)
	if err != nil {
		t.Fatal(err)
	}
	close(r.DeltaEV, 6.802846561497)
	close(*r.PotentialV, 2.402846561497)
	close(*r.ErrorV, 0.402846561497)
	state.Charge = -1
	state.Gibbs = &reduced
	req.Direction = "reduction"
	r, err = redoxEnergy(req, ref, state)
	if err != nil {
		t.Fatal(err)
	}
	close(r.DeltaKcal, -125.50189481262)
	close(*r.PotentialV, 1.0422772491976)
	req.Mode = "vertical"
	req.AbsoluteReferenceV = nil
	req.ExperimentalV = nil
	if _, err := redoxEnergy(req, ref, state); err == nil {
		t.Fatal("optimized states accepted as vertical")
	}
	ref.Optimized = false
	state.Optimized = false
	ref.Electronic = &base
	state.Electronic = &reduced
	if r, err := redoxEnergy(req, ref, state); err != nil || r.PotentialV != nil {
		t.Fatal(r, err)
	}
	state.GeometryDigest = [32]byte{1}
	if _, err := redoxEnergy(req, ref, state); err == nil {
		t.Fatal("changed starting geometry accepted")
	}
}

func TestRedoxReadsCompletedOUTAndRejectsTampering(t *testing.T) {
	jobs, err := redoxDrafts(redoxDraftRequest{XYZ: acceptanceWater, Mode: "vertical", Functional: "PBE0", Basis: "def2-SVP", Solvation: "Gas phase", Multiplicities: [3]int{1, 2, 2}})
	if err != nil {
		t.Fatal(err)
	}
	q := &JobQueue{}
	for i, job := range jobs[:2] {
		id := fmt.Sprint(i)
		folder := t.TempDir()
		s := job.Stages[0]
		for _, f := range job.Files {
			if err := os.WriteFile(filepath.Join(folder, f.Name), f.bytes(), 0600); err != nil {
				t.Fatal(err)
			}
		}
		output := []byte(fmt.Sprintf("Program Version 6.1.1\nSCF CONVERGED AFTER 4 CYCLES\nFINAL SINGLE POINT ENERGY %.5f\nORCA TERMINATED NORMALLY\n", -75+0.25*float64(i)))
		out := stageStem(s.Input) + ".out"
		if err := os.WriteFile(filepath.Join(folder, out), output, 0600); err != nil {
			t.Fatal(err)
		}
		proof, _ := json.Marshal(stageArtifactReceipt{Producer: s.Input, RecordedAt: time.Now(), Outputs: map[string][32]byte{out: sha256.Sum256(output)}})
		if err := os.WriteFile(filepath.Join(folder, s.Input+".artifacts.json"), proof, 0600); err != nil {
			t.Fatal(err)
		}
		q.Jobs = append(q.Jobs, &QueueEntry{ID: id, State: "Completed", Request: job, Job: &Job{Folder: folder, CompletedStages: []string{s.Input}}})
	}
	x, err := q.researchEvidence(researchResultRef{"0", jobs[0].Stages[0].Input})
	if err != nil {
		t.Fatal(err)
	}
	y, err := q.researchEvidence(researchResultRef{"1", jobs[1].Stages[0].Input})
	if err != nil {
		t.Fatal(err)
	}
	if r, err := redoxEnergy(redoxAnalysisRequest{Mode: "vertical", Direction: "oxidation"}, x, y); err != nil || r.DeltaEh != 0.25 {
		t.Fatal(r, err)
	}
	if err := os.WriteFile(y.Output, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := q.researchEvidence(researchResultRef{"1", jobs[1].Stages[0].Input}); err == nil {
		t.Fatal("modified OUT was accepted")
	}
}
