package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAcceptanceRequestsAndTestModeReporting(t *testing.T) {
	if len(acceptanceRequests(false)) != 7 || len(acceptanceRequests(true)) != 8 {
		t.Fatal("wrong acceptance case count")
	}
	for _, job := range acceptanceRequests(true) {
		if report := preflight(job); !report.OK {
			t.Fatalf("%s: %v", job.Acceptance, report.Errors)
		}
		if !matchesAcceptanceFixture(job) {
			t.Fatalf("incorrect fixture %s", job.Acceptance)
		}
	}
	t.Setenv("ORCA_NOVA_TEST_MODE", "1")
	req := acceptanceRequests(false)[0]
	folder := t.TempDir()
	out := []byte("Program Version 6.1.1\nSCF CONVERGED AFTER 5 CYCLES\nFINAL SINGLE POINT ENERGY -75.1234\nORCA TERMINATED NORMALLY\n")
	if err := os.WriteFile(filepath.Join(folder, "acceptance_sp.out"), out, 0600); err != nil {
		t.Fatal(err)
	}
	write := func() []byte {
		if err := writeAcceptanceReport(req, &Job{Folder: folder}, reviewedEngine{Path: "test", SHA256: "test"}, true); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(folder, "ORCA_ACCEPTANCE.json"))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if raw := write(); !bytes.Contains(raw, []byte(`"checksPassed": true`)) || !bytes.Contains(raw, []byte(`"installedEngineChecksPassed": false`)) {
		t.Fatal(string(raw))
	}
	req.Files[1].Content += "# edited fixture"
	if raw := write(); !bytes.Contains(raw, []byte(`"checksPassed": false`)) {
		t.Fatal(string(raw))
	}
}
