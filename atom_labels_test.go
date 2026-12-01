package main

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestAtomGraphCandidatesReportSymmetry(t *testing.T) {
	// Permute O and the first H. The graph identifies O uniquely and both H as equivalent.
	target := "3\nWater reordered\nH 0 0.763239 -0.477047\nO 0 0 0.119262\nH 0 -0.763239 -0.477047\n"
	for index, want := range map[int][]int{0: {1}, 1: {0, 2}} {
		got, err := atomCandidates(acceptanceWater, target, index)
		if err != nil || !slices.Equal(got, want) {
			t.Fatal(index, got, err)
		}
	}
}

func TestAtomLabelPersistenceSchemeAndEvidence(t *testing.T) {
	q := mockQueue(t)
	inputs := []string{"a.inp", "b.inp"}
	for i, id := range []string{"a", "b"} {
		q.Jobs = append(q.Jobs, &QueueEntry{ID: id, Label: id, State: "Completed", Job: &Job{Folder: filepath.Join(t.TempDir(), id), CompletedStages: []string{inputs[i]}}})
	}
	spin, charge := -0.25, -0.1
	a := atomStage{Entry: *q.Jobs[0], Stage: Stage{Input: "a.inp"}, Atoms: []string{"C", "N"}, EvidenceSHA: "first"}
	b := atomStage{Entry: *q.Jobs[1], Stage: Stage{Input: "b.inp"}, Atoms: []string{"N", "C"}, EvidenceSHA: "second"}
	if err := q.storeAtomLabels(a, b, 0, 1, "C2"); err != nil {
		t.Fatal(err)
	}
	loaded := newJobQueue(q.app, q.path)
	b.Entry = *loaded.Jobs[1]
	b.Analysis.Populations = map[string][]AtomicPopulation{"Mulliken": {{Index: 1, Element: "C", Spin: &spin, Charge: charge}}}
	got := compareAtomLabel(b, "C2", "Mulliken")
	if got.Index == nil || *got.Index != 1 || got.Spin == nil || *got.Spin != -0.25 || got.Charge == nil || *got.Charge != -0.1 {
		t.Fatal(got)
	}
	if wrong := compareAtomLabel(b, "C2", "Loewdin"); wrong.Spin != nil || wrong.Charge != nil {
		t.Fatal("mixing schemes", wrong)
	}
	b.EvidenceSHA = "changed"
	if stale := compareAtomLabel(b, "C2", "Mulliken"); stale.Spin != nil {
		t.Fatal("stale label reused", stale)
	}

	// Reject a conflict in the second calculation atomically.
	a.Atoms = []string{"C", "C"}
	if err := q.storeAtomLabels(a, b, 1, 1, "NEW"); err == nil {
		t.Fatal("conflicting label accepted")
	}
	if _, exists := q.Jobs[0].AtomLabels["a.inp"]["NEW"]; exists {
		t.Fatal("partial assignment escaped rejection")
	}
}
