package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type redoxDraftRequest struct {
	Name, XYZ, Mode, Functional, Basis, Solvation, Solvent string
	Charge                                                 int
	Multiplicities                                         [3]int
}

type researchResultRef struct{ Job, Stage string }

type redoxAnalysisRequest struct {
	Neutral, Changed                                           researchResultRef
	Mode, Direction, Electrode, ReferenceSource, StandardState string
	AbsoluteReferenceV, ExperimentalV                          *float64
}

type researchStateEvidence struct {
	OrcaAnalysis
	GeometryDigest [32]byte
	Composition    map[string]int
	Electrons      int
	Output         string
	Input          string
}

type redoxResult struct {
	DeltaEh, DeltaEV, DeltaKcal                                           float64
	AbsoluteReferenceV, PotentialV, ErrorV                                *float64
	Temperature                                                           *float64
	Inputs, Outputs                                                       [2]string
	Solvation, Mode, Direction, Electrode, ReferenceSource, StandardState string
}

var redoxToken = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_+./-]*$`)
var redoxSpinKeyword = regexp.MustCompile(`(?im)(^![^\r\n]*?)[ \t]+[ru]ks\b`)
var redoxSolvation = regexp.MustCompile(`^(?:smd|cpcm)\([a-z0-9_+./-]+\)$`)

func redoxDrafts(input redoxDraftRequest) ([]RunRequest, error) {
	if input.Mode != "vertical" && input.Mode != "adiabatic" {
		return nil, fmt.Errorf("Vertical 또는 Adiabatic을 선택하세요")
	}
	if !redoxToken.MatchString(input.Functional) || !redoxToken.MatchString(input.Basis) {
		return nil, fmt.Errorf("Functional과 Basis Set을 선택하세요")
	}
	if input.Charge < -100 || input.Charge > 100 {
		return nil, fmt.Errorf("기준 전하 범위를 확인하세요")
	}
	if _, _, err := parseXYZAtoms(input.XYZ); err != nil {
		return nil, err
	}
	model := ""
	if input.Solvation != "" && input.Solvation != "Gas phase" {
		if (input.Solvation != "CPCM" && input.Solvation != "SMD") || !redoxToken.MatchString(input.Solvent) {
			return nil, fmt.Errorf("용매 모델과 용매를 확인하세요")
		}
		model = " " + input.Solvation + "(" + input.Solvent + ")"
	}
	keywords := ""
	if input.Mode == "adiabatic" {
		keywords = " Opt Freq"
	}
	labels := []string{"reference", "oxidized", "reduced"}
	var jobs []RunRequest
	for i, change := range []int{0, 1, -1} {
		charge, mult := input.Charge+change, input.Multiplicities[i]
		spin := ""
		if mult > 1 {
			spin = "UKS "
		}
		label := safeLabel(input.Name) + "_" + input.Mode + "_" + labels[i]
		stem := "redox_" + input.Mode + "_" + labels[i]
		xyzFile, inpFile := stem+"_source.xyz", stem+".inp"
		basis := " " + input.Basis
		if strings.EqualFold(input.Functional, "r2SCAN-3c") {
			basis = ""
		}
		text := fmt.Sprintf("! %s%s%s TightSCF DEFGRID3%s%s\n%%pal\n nprocs 1\nend\n%%maxcore 512\n* xyzfile %d %d %s\n", spin, input.Functional, basis, keywords, model, charge, mult, xyzFile)
		job := normalizeORCARequest(RunRequest{Label: label, Files: []JobFile{{Name: xyzFile, Content: input.XYZ}, {Name: inpFile, Content: text}}, Stages: []Stage{{Name: labels[i], Input: inpFile, Source: xyzFile, Opt: input.Mode == "adiabatic"}}})
		if report := preflight(job); !report.OK {
			return nil, fmt.Errorf("%s: %s", labels[i], strings.Join(report.Errors, " / "))
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func redoxSettings(input string) string {
	clean := autoPALBlock.ReplaceAllString(input, "")
	clean = maxcorePattern.ReplaceAllString(clean, "")
	clean = redoxSpinKeyword.ReplaceAllString(clean, "$1")
	return comparisonSettings(clean)
}

func redoxEnergy(req redoxAnalysisRequest, a, b researchStateEvidence) (redoxResult, error) {
	r := redoxResult{Mode: req.Mode, Direction: req.Direction, Inputs: [2]string{a.Input, b.Input}, Outputs: [2]string{a.Output, b.Output}}
	chargeStep := 1
	if req.Direction == "reduction" {
		chargeStep = -1
	} else if req.Direction != "oxidation" {
		return r, fmt.Errorf("산화 또는 환원을 선택하세요")
	}
	if a.EngineVersion == "" || a.EngineVersion != b.EngineVersion || !a.Normal || !b.Normal || !a.SCFConverged || !b.SCFConverged || a.Multiplicity < 1 || b.Multiplicity < 1 || b.Charge-a.Charge != chargeStep {
		return r, fmt.Errorf("같은 ORCA 버전에서 수렴한 1전자 %s 상태 쌍이 필요합니다", req.Direction)
	}
	if a.GeometryDigest == ([32]byte{}) || a.GeometryDigest != b.GeometryDigest || a.MolecularFormula == "" || a.MolecularFormula != b.MolecularFormula {
		return r, fmt.Errorf("같은 분자의 승인된 시작 XYZ가 필요합니다")
	}
	if a.Settings == "" || a.Settings != b.Settings {
		return r, fmt.Errorf("방법, 기저집합, 용매 또는 수치 설정이 다릅니다")
	}
	x, y := a.Electronic, b.Electronic
	if req.Mode == "adiabatic" {
		if !a.Optimized || !b.Optimized || a.ImaginaryCount == nil || b.ImaginaryCount == nil || *a.ImaginaryCount != 0 || *b.ImaginaryCount != 0 || a.Temperature == nil || b.Temperature == nil || *a.Temperature <= 0 || *a.Temperature != *b.Temperature {
			return r, fmt.Errorf("Adiabatic Gibbs에는 같은 온도에서 확인된 두 최적화 최소점과 Frequency가 필요합니다")
		}
		r.Temperature = a.Temperature
		x, y = a.Gibbs, b.Gibbs
	} else if req.Mode == "vertical" {
		if a.Optimized || b.Optimized {
			return r, fmt.Errorf("Vertical 비교에는 동일한 XYZ의 고정 구조 Single Point가 필요합니다")
		}
	} else {
		return r, fmt.Errorf("Vertical 또는 Adiabatic을 선택하세요")
	}
	if x == nil || y == nil || !isFinite(*x) || !isFinite(*y) {
		return r, fmt.Errorf("필요 에너지가 OUT에 없습니다")
	}
	r.DeltaEh = *y - *x
	r.DeltaEV = r.DeltaEh * ehToEV
	r.DeltaKcal = r.DeltaEh * ehToKcal
	if req.ExperimentalV != nil && req.AbsoluteReferenceV == nil {
		return r, fmt.Errorf("실험값 오차를 계산하려면 공통 기준 전극 설정을 입력하세요")
	}
	solvationCount := 0
	for key := range keywordLine(a.Settings) {
		if redoxSolvation.MatchString(key) {
			r.Solvation = key
			solvationCount++
		}
	}
	if solvationCount > 1 {
		return r, fmt.Errorf("용매 모델 또는 용매가 여러 개입니다")
	}
	if req.AbsoluteReferenceV != nil {
		if req.Mode != "adiabatic" || r.Solvation == "" || !isFinite(*req.AbsoluteReferenceV) || strings.TrimSpace(req.Electrode) == "" || strings.TrimSpace(req.ReferenceSource) == "" || strings.TrimSpace(req.StandardState) == "" {
			return r, fmt.Errorf("용액 전위에는 Adiabatic Gibbs, 용매, 절대 기준 전위·출처, 표준상태가 필요합니다")
		}
		r.Electrode, r.ReferenceSource, r.StandardState = req.Electrode, req.ReferenceSource, req.StandardState
		value := float64(chargeStep)*r.DeltaEV - *req.AbsoluteReferenceV
		r.AbsoluteReferenceV, r.PotentialV = req.AbsoluteReferenceV, &value
		if req.ExperimentalV != nil && isFinite(*req.ExperimentalV) {
			difference := value - *req.ExperimentalV
			r.ErrorV = &difference
		}
	}
	return r, nil
}

func (q *JobQueue) researchStage(ref researchResultRef) (QueueEntry, Stage, error) {
	var e QueueEntry
	var stage Stage
	q.mu.Lock()
	for _, candidate := range q.Jobs {
		if candidate.ID != ref.Job || candidate.State != "Completed" || candidate.Job == nil {
			continue
		}
		e = *candidate
		for _, s := range e.Request.Stages {
			if s.Input == ref.Stage {
				stage = s
				break
			}
		}
		break
	}
	q.mu.Unlock()
	if stage.Input == "" || !safeName(stage.Input) || !safeName(stage.Source) || !safeName(stageStem(stage.Input)+".out") {
		return QueueEntry{}, Stage{}, fmt.Errorf("완료된 Queue 단계를 선택하세요")
	}
	finished := false
	for _, name := range e.Job.CompletedStages {
		if name == stage.Input {
			finished = true
			break
		}
	}
	if !finished {
		return QueueEntry{}, Stage{}, fmt.Errorf("%s 단계의 완료 기록이 없습니다", stage.Input)
	}
	return e, stage, nil
}

func (q *JobQueue) researchEvidence(ref researchResultRef) (researchStateEvidence, error) {
	e, stage, err := q.researchStage(ref)
	if err != nil {
		return researchStateEvidence{}, err
	}
	var input, xyz []byte
	for _, f := range e.Request.Files {
		if f.Name == stage.Input {
			input = f.bytes()
		}
		if f.Name == stage.Source {
			xyz = f.bytes()
		}
	}
	for name, expected := range map[string][]byte{stage.Source: xyz, stage.Input: input} {
		data, err := os.ReadFile(filepath.Join(e.Job.Folder, name))
		if err != nil || len(expected) == 0 || !bytes.Equal(data, expected) {
			return researchStateEvidence{}, fmt.Errorf("%s에서 원본 %s를 확인할 수 없습니다", e.Label, name)
		}
	}
	digest, err := hashHATArtifact(e.Job.Folder, stage.Source)
	if err != nil {
		return researchStateEvidence{}, err
	}
	a, outputPath, err := readResearchOUT(e, stage, string(input))
	if err != nil {
		return researchStateEvidence{}, err
	}
	a.MolecularFormula = molecularFormula(string(xyz))
	atoms, _, err := xyzGeometry(string(xyz))
	if err != nil {
		return researchStateEvidence{}, err
	}
	composition := make(map[string]int)
	electrons := -a.Charge
	for _, symbol := range atoms {
		composition[symbol]++
		electrons += atomicNumbers[symbol]
	}
	a.Settings = redoxSettings(string(input))
	return researchStateEvidence{OrcaAnalysis: a, GeometryDigest: digest, Composition: composition, Electrons: electrons, Output: outputPath, Input: filepath.Join(e.Job.Folder, stage.Input)}, nil
}

func readResearchOUT(e QueueEntry, stage Stage, input string) (OrcaAnalysis, string, error) {
	outputName := stageStem(stage.Input) + ".out"
	outputPath := filepath.Join(e.Job.Folder, outputName)
	out, err := os.Open(outputPath)
	if err != nil {
		return OrcaAnalysis{}, "", err
	}
	defer out.Close()
	hash := sha256.New()
	a, err := ParseOrcaOutput(io.TeeReader(out, hash), outputName, input)
	if err != nil || !a.Found {
		return OrcaAnalysis{}, "", fmt.Errorf("%s OUT 근거를 읽을 수 없습니다", e.Label)
	}
	record, err := os.ReadFile(filepath.Join(e.Job.Folder, stage.Input+".artifacts.json"))
	if err == nil {
		var receipt stageArtifactReceipt
		if err := json.Unmarshal(record, &receipt); err != nil {
			return OrcaAnalysis{}, "", err
		}
		expected := receipt.Outputs[outputName]
		if receipt.Producer != "" && (receipt.Producer != stage.Input || !bytes.Equal(expected[:], hash.Sum(nil))) {
			return OrcaAnalysis{}, "", fmt.Errorf("%s OUT이 완료 단계의 기록과 다릅니다", e.Label)
		}
	} else if !os.IsNotExist(err) {
		return OrcaAnalysis{}, "", err
	}

	return a, outputPath, nil
}

func (a *App) researchRedoxRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, 405, "Method not allowed")
		return
	}
	body := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20))
	if r.URL.Path == "/api/research/redox-drafts" {
		var req redoxDraftRequest
		if body.Decode(&req) != nil {
			fail(w, 400, "초안 입력을 읽을 수 없습니다")
			return
		}
		result, err := redoxDrafts(req)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		respond(w, 200, result)
		return
	}
	var req redoxAnalysisRequest
	if body.Decode(&req) != nil || a.queue == nil {
		fail(w, 400, "비교 입력을 읽을 수 없습니다")
		return
	}
	x, err := a.queue.researchEvidence(req.Neutral)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	y, err := a.queue.researchEvidence(req.Changed)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	result, err := redoxEnergy(req, x, y)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	respond(w, 200, result)
}
