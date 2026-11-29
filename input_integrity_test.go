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
