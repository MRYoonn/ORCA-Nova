package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageIntegrityRejectsModifiedOriginalAndGeneratedXYZ(t *testing.T) {
	req := resourceTestRequest("verified")
	folder := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range req.Files {
		write(f.Name, f.Content)
	}
	integrity := newStageIntegrity(folder, req.Files)
	if err := integrity.check(req.Stages[0], false); err != nil {
		t.Fatal(err)
	}
	write("mol.xyz", req.Files[0].Content+"\n")
	if err := integrity.check(req.Stages[0], false); err == nil {
		t.Fatal("modified original accepted")
	}
	write("mol.xyz", req.Files[0].Content)
	write("first.xyz", req.Files[0].Content)
	if err := integrity.check(req.Stages[1], false); err == nil {
		t.Fatal("unverified artifact accepted")
	}
	if err := integrity.record(req.Stages[0], false, false); err != nil {
		t.Fatal(err)
	}
	if err := integrity.check(req.Stages[1], false); err != nil {
		t.Fatal(err)
	}
	write("first.xyz", req.Files[0].Content+"\n")
	if err := integrity.check(req.Stages[1], false); err == nil {
		t.Fatal("changed generated artifact accepted")
	}
	if err := integrity.record(req.Stages[0], false, true); err == nil || !strings.Contains(err.Error(), "first.xyz") {
		t.Fatal(err)
	}
}

func TestApprovedGBWAndGeneratedHessianProvenance(t *testing.T) {
	req := resourceTestRequest("artifact provenance")
	req.Files[1].Content = strings.Replace(req.Files[1].Content, " Opt", " Opt Freq MOREAD", 1) + "\n%moinp \"seed.gbw\"\n"
	req.Files[2].Content += "\n%geom\n InHess Read\n InHessName \"first.hess\"\nend\n"
	req.Files = append(req.Files, JobFile{Name: "seed.gbw", Data: []byte{255, 0, 3}})
	if report := preflight(req); !report.OK {
		t.Fatal(report.Errors)
	}
	if _, _, err := resources(req); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range req.Files {
		write(file.Name, file.bytes())
	}
	integrity := newStageIntegrity(folder, req.Files)
	if err := integrity.check(req.Stages[0], false); err != nil {
		t.Fatal(err)
	}
	write("seed.gbw", []byte{255, 0, 4})
	if err := integrity.check(req.Stages[0], false); err == nil || !strings.Contains(err.Error(), "seed.gbw") {
		t.Fatal(err)
	}
	write("seed.gbw", req.Files[3].Data)
	write("first.xyz", req.Files[0].bytes())
	write("first.hess", []byte("validated Hessian fixture"))
	write("first.spin.cube", []byte("CUBE fixture"))
	if err := integrity.check(req.Stages[1], false); err == nil {
		t.Fatal("unverified Hessian accepted")
	}
	if err := integrity.record(req.Stages[0], false, false); err != nil {
		t.Fatal(err)
	}
	if err := integrity.check(req.Stages[1], false); err != nil {
		t.Fatal(err)
	}
	write("first.hess", []byte("modified Hessian"))
	if err := integrity.record(req.Stages[0], false, true); err == nil || !strings.Contains(err.Error(), "first.hess") {
		t.Fatal(err)
	}
	if err := integrity.check(req.Stages[1], false); err == nil || !strings.Contains(err.Error(), "first.hess") {
		t.Fatal(err)
	}
	if report := preflight(RunRequest{Files: req.Files[:3], Stages: req.Stages}); report.OK {
		t.Fatal("unregistered external GBW passed preflight")
	}
}
