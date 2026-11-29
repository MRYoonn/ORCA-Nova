package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const acceptanceWater = "3\nPublic ORCA Nova water fixture\nO 0 0 0.119262\nH 0 0.763239 -0.477047\nH 0 -0.763239 -0.477047\n"
const acceptanceOxygen = "2\nPublic ORCA Nova oxygen fixture\nO 0 0 0\nO 0 0 1.21\n"

func acceptanceRequests(parallel bool) []RunRequest {
	type fixture struct {
		id, title, xyz, method, extra string
		charge, multiplicity, cores   int
		opt                           bool
	}
	cases := []fixture{
		{"sp", "H₂O Single Point", acceptanceWater, "HF def2-SVP TightSCF", "", 0, 1, 1, false},
		{"opt", "H₂O Optimization", acceptanceWater, "HF def2-SVP TightSCF Opt", "", 0, 1, 1, true},
		{"freq", "H₂O Opt + Freq", acceptanceWater, "HF def2-SVP TightSCF Opt Freq", "", 0, 1, 1, true},
		{"cation", "H₂O Radical Cation", acceptanceWater, "UKS PBE0 def2-SVP TightSCF", "", 1, 2, 1, false},
		{"anion", "O₂ Radical Anion", acceptanceOxygen, "UKS PBE0 def2-SVPD TightSCF", "", -1, 2, 1, false},
		{"triplet", "O₂ Triplet", acceptanceOxygen, "UKS PBE0 def2-SVP TightSCF", "", 0, 3, 1, false},
		{"tddft", "H₂O TD-DFT", acceptanceWater, "PBE0 def2-SVPD TightSCF", "%tddft\n nroots 2\nend\n", 0, 1, 1, false},
	}
	if parallel {
		cases = append(cases, fixture{"parallel", "H₂O PAL2", acceptanceWater, "HF def2-SVP TightSCF", "", 0, 1, 2, false})
	}
	jobs := make([]RunRequest, 0, len(cases))
	for _, f := range cases {
		name := "acceptance_" + f.id
		xyz, input := name+"_source.xyz", name+".inp"
		contents := fmt.Sprintf("! %s\n%%pal\n nprocs %d\nend\n%%maxcore 128\n%s* xyzfile %d %d %s\n", f.method, f.cores, f.extra, f.charge, f.multiplicity, xyz)
		jobs = append(jobs, RunRequest{
			Label: "Acceptance · " + f.title, Acceptance: f.id,
			Files:  []JobFile{{Name: xyz, Content: f.xyz}, {Name: input, Content: contents}},
			Stages: []Stage{{Name: f.title, Input: input, Source: xyz, Opt: f.opt}},
		})
	}
	return jobs
}

func (a *App) acceptanceRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		fail(w, 405, "Method not allowed")
		return
	}
	if runtime.GOOS != "windows" {
		fail(w, 400, "설치 엔진 검증 초안은 Windows에서 사용할 수 있습니다")
		return
	}
	a.mu.Lock()
	path := a.cfg.ORCAExe
	a.mu.Unlock()
	engine, err := identifyEngine(path)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	respond(w, 200, struct {
		Engine reviewedEngine `json:"engine"`
		Jobs   []RunRequest   `json:"jobs"`
	}{engine, acceptanceRequests(r.URL.Query().Get("parallel") == "1")})
}

func acceptanceCheck(a OrcaAnalysis, id string) bool {
	if a.EngineVersion == "" || !a.Normal || !a.SCFConverged || a.Electronic == nil {
		return false
	}
	switch id {
	case "opt":
		return a.Optimized
	case "freq":
		return a.Optimized && a.Gibbs != nil && a.ImaginaryCount != nil && *a.ImaginaryCount == 0
	case "tddft":
		return len(a.Roots) > 0
	case "sp", "cation", "anion", "triplet", "parallel":
		return true
	}
	return false
}

func matchesAcceptanceFixture(req RunRequest) bool {
	for _, fixture := range acceptanceRequests(true) {
		if fixture.Acceptance != req.Acceptance {
			continue
		}
		if len(req.Stages) != 1 || req.Stages[0] != fixture.Stages[0] || len(req.Files) != len(fixture.Files) {
			return false
		}
		for i, f := range fixture.Files {
			if req.Files[i].Name != f.Name || !bytes.Equal(req.Files[i].bytes(), f.bytes()) {
				return false
			}
		}
		return true
	}
	return false
}

func writeAcceptanceReport(req RunRequest, job *Job, engine reviewedEngine, executed bool) error {
	if req.Acceptance == "" || len(req.Stages) != 1 {
		return nil
	}
	s := req.Stages[0]
	filename := stageStem(s.Input) + ".out"
	out, err := os.Open(filepath.Join(job.Folder, filename))
	var result OrcaAnalysis
	if err == nil {
		var input string
		for _, f := range req.Files {
			if f.Name == s.Input {
				input = f.Content
				break
			}
		}
		result, _ = ParseOrcaOutput(out, filename, input)
		out.Close()
	}
	fixture := matchesAcceptanceFixture(req)
	testMode := os.Getenv("ORCA_NOVA_TEST_MODE") == "1" || os.Getenv("CI") == "true" || runtime.GOOS != "windows"
	observed := fixture && executed && acceptanceCheck(result, req.Acceptance)
	report := struct {
		Schema                      string         `json:"schema"`
		Scenario                    string         `json:"scenario"`
		Engine                      reviewedEngine `json:"engine"`
		ObservedVersion             string         `json:"observedVersion,omitempty"`
		RecordedAt                  time.Time      `json:"recordedAt"`
		Output                      string         `json:"output"`
		FixtureMatches              bool           `json:"fixtureMatches"`
		ChecksPassed                bool           `json:"checksPassed"`
		CIOrTestMode                bool           `json:"ciOrTestMode"`
		InstalledEngineChecksPassed bool           `json:"installedEngineChecksPassed"`
	}{"orca-nova-engine-observation-v1", req.Acceptance, engine, result.EngineVersion, time.Now().UTC(), filename, fixture, observed, testMode, observed && !testMode && engine.SHA256 != ""}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(job.Folder, "ORCA_ACCEPTANCE.json"), data, 0600)
}
