package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

type atomLabel struct {
	Index                int
	Element, EvidenceSHA string
}

type atomStage struct {
	Entry            QueueEntry
	Stage            Stage
	Atoms            []string
	XYZ, EvidenceSHA string
	Output           string
	Analysis         OrcaAnalysis
	OrderWarning     string
}

type atomLabelsRequest struct {
	Action, Label, Scheme       string
	Reference, Target           researchResultRef
	ReferenceIndex, TargetIndex int
	ReferenceSHA, TargetSHA     string
	Results                     []researchResultRef
}

type atomLabelRow struct {
	Job, Stage, Element, Output string
	Index                       *int
	Spin, Charge, S2            *float64
	Status                      string
}

var atomLabelPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_'\-]{0,23}$`)

func (q *JobQueue) atomStage(ref researchResultRef) (atomStage, error) {
	e, s, err := q.researchStage(ref)
	if err != nil {
		return atomStage{}, err
	}
	folder := e.Job.Folder
	read := func(name string, expect []byte, receipt map[string][32]byte) ([]byte, error) {
		if !safeName(name) {
			return nil, fmt.Errorf("잘못된 산출물 이름 %s", name)
		}
		data, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			return nil, err
		}
		if len(expect) > 0 && !bytes.Equal(data, expect) {
			return nil, fmt.Errorf("%s가 승인 파일과 다릅니다", name)
		}
		if sum, ok := receipt[name]; ok && sum != sha256.Sum256(data) {
			return nil, fmt.Errorf("%s의 기록된 해시가 다릅니다", name)
		}
		return data, nil
	}
	var expectedINP, expectedXYZ []byte
	for _, f := range e.Request.Files {
		if f.Name == s.Input {
			expectedINP = f.bytes()
		}
		if f.Name == s.Source {
			expectedXYZ = f.bytes()
		}
	}
	if len(expectedINP) == 0 {
		return atomStage{}, fmt.Errorf("승인 INP가 없습니다")
	}
	input, err := read(s.Input, expectedINP, nil)
	if err != nil {
		return atomStage{}, err
	}
	var receipt stageArtifactReceipt
	data, err := os.ReadFile(filepath.Join(folder, s.Input+".artifacts.json"))
	if err == nil {
		if err := json.Unmarshal(data, &receipt); err != nil {
			return atomStage{}, err
		}
	} else if !os.IsNotExist(err) {
		return atomStage{}, err
	}
	if len(expectedXYZ) == 0 && receipt.Producer == "" {
		return atomStage{}, fmt.Errorf("선행 XYZ의 해시 기록이 없습니다")
	}
	before, err := read(s.Source, expectedXYZ, nil)
	if err != nil {
		return atomStage{}, err
	}
	if receipt.Producer != "" && (receipt.Producer != s.Input || receipt.Inputs[strings.ToLower(s.Source)] != sha256.Sum256(before)) {
		return atomStage{}, fmt.Errorf("시작 XYZ가 완료 시점과 다릅니다")
	}
	geometry := before
	warning := "동일 원소 사이의 원자 대응은 구조와 결합을 직접 확인하세요."
	if final := stageGeometry(s); final != "" {
		geometry, err = read(final, nil, receipt.Outputs)
		if err != nil {
			return atomStage{}, err
		}
		if !sameElements(before, geometry) {
			return atomStage{}, fmt.Errorf("최적화 전후 원소 순서가 다릅니다")
		}
		if m1, e1 := parseTripletXYZ(string(before)); e1 == nil {
			if m2, e2 := parseTripletXYZ(string(geometry)); e2 == nil && len(hatChanges(m1, m2, -1, -1)) > 0 {
				warning = "최적화 전후 결합 후보가 달라졌습니다. 원자 순서와 구조 변화를 확인하세요."
			}
		}
	}
	atoms, _, err := xyzGeometry(string(geometry))
	if err != nil {
		return atomStage{}, err
	}
	a, out, err := readResearchOUT(e, s, string(input))
	if err != nil {
		return atomStage{}, err
	}
	if !a.Normal || !a.SCFConverged {
		return atomStage{}, fmt.Errorf("수렴한 완료 OUT이 필요합니다")
	}
	gHash := sha256.Sum256(geometry)
	outSum, err := hashHATArtifact(folder, filepath.Base(out))
	if err != nil {
		return atomStage{}, err
	}
	return atomStage{Entry: e, Stage: s, Atoms: atoms, XYZ: string(geometry), EvidenceSHA: hex.EncodeToString(gHash[:]) + ":" + hex.EncodeToString(outSum[:]), Output: out, Analysis: a, OrderWarning: warning}, nil
}

func atomNeighbors(m tripMolecule, index int) []string {
	var out []string
	for _, j := range tripNeighbors(m, index, "") {
		out = append(out, m.Atoms[j]+fmt.Sprint(len(tripNeighbors(m, j, ""))))
	}
	sort.Strings(out)
	return out
}

func atomCandidates(source, target string, index int) ([]int, error) {
	a, err := parseTripletXYZ(source)
	if err != nil {
		return nil, err
	}
	b, err := parseTripletXYZ(target)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(a.Atoms) {
		return nil, fmt.Errorf("기준 ORCA index를 확인하세요")
	}
	neighbors := atomNeighbors(a, index)
	best := int(^uint(0) >> 1)
	var candidates []int
	for i, symbol := range b.Atoms {
		if symbol != a.Atoms[index] {
			continue
		}
		other := atomNeighbors(b, i)
		diff := len(neighbors) + len(other)
		for x, y := 0, 0; x < len(neighbors) && y < len(other); {
			if diff := strings.Compare(neighbors[x], other[y]); diff < 0 {
				x++
			} else if diff > 0 {
				y++
			} else {
				x++
				y++
				diff -= 2
			}
		}
		if diff < best {
			best = diff
			candidates = nil
		}
		if diff == best {
			candidates = append(candidates, i)
		}
	}
	return candidates, nil
}

func (q *JobQueue) storeAtomLabels(a, b atomStage, ai, bi int, label string) error {
	if ai < 0 || ai >= len(a.Atoms) || bi < 0 || bi >= len(b.Atoms) || a.Atoms[ai] != b.Atoms[bi] {
		return fmt.Errorf("두 ORCA index가 같은 원소인지 확인하세요")
	}
	if a.Entry.ID == b.Entry.ID && a.Stage.Input == b.Stage.Input {
		return fmt.Errorf("서로 다른 계산 결과를 선택하세요")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	stages := [2]atomStage{a, b}
	indices := [2]int{ai, bi}
	var jobs [2]*QueueEntry
	for i, stage := range stages {
		for _, j := range q.Jobs {
			if j.ID == stage.Entry.ID && j.State == "Completed" && j.Job != nil && j.Job.Folder == stage.Entry.Job.Folder {
				jobs[i] = j
				break
			}
		}
		if jobs[i] == nil {
			return fmt.Errorf("Queue가 변경되었습니다. 매핑을 다시 확인하세요")
		}
	}
	original := map[*QueueEntry]map[string]map[string]atomLabel{}
	updates := map[*QueueEntry]map[string]map[string]atomLabel{}
	for i, j := range jobs {
		stage := stages[i]
		index := indices[i]
		if _, saved := original[j]; !saved {
			original[j] = j.AtomLabels
		}
		current := j.AtomLabels
		if pending, exists := updates[j]; exists {
			current = pending
		}
		labels := maps.Clone(current)
		if labels == nil {
			labels = map[string]map[string]atomLabel{}
		}
		row := maps.Clone(labels[stage.Stage.Input])
		if row == nil {
			row = map[string]atomLabel{}
		}
		for key, value := range row {
			if key != label && value.Index == index {
				return fmt.Errorf("이 원자에 이미 %s 라벨이 있습니다", key)
			}
		}
		row[label] = atomLabel{index, stage.Atoms[index], stage.EvidenceSHA}
		labels[stage.Stage.Input] = row
		updates[j] = labels
	}
	for j, replacement := range updates {
		j.AtomLabels = replacement
	}
	if err := q.saveLocked(); err != nil {
		for j, old := range original {
			j.AtomLabels = old
		}
		return err
	}
	return nil
}

func compareAtomLabel(stage atomStage, label, scheme string) atomLabelRow {
	row := atomLabelRow{Job: stage.Entry.Label, Stage: stage.Stage.Name, Output: stage.Output, Status: "라벨 미등록"}
	assigned, ok := stage.Entry.AtomLabels[stage.Stage.Input][label]
	if !ok {
		return row
	}
	if assigned.EvidenceSHA != stage.EvidenceSHA {
		row.Status = "구조 또는 OUT 변경 · 재확인"
		return row
	}
	row.Index, row.Element, row.S2 = &assigned.Index, assigned.Element, stage.Analysis.S2
	pop := stage.Analysis.Populations[scheme]
	i := slices.IndexFunc(pop, func(p AtomicPopulation) bool { return p.Index == assigned.Index && p.Element == assigned.Element })
	if i < 0 {
		row.Status = scheme + " 근거 없음"
		return row
	}
	row.Spin, row.Charge = pop[i].Spin, &pop[i].Charge
	row.Status = "확인"
	return row
}

func (a *App) atomLabelsRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, 405, "Method not allowed")
		return
	}
	var req atomLabelsRequest
	if a.queue == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req) != nil {
		fail(w, 400, "매핑 요청을 읽을 수 없습니다")
		return
	}
	label := strings.ToUpper(strings.TrimSpace(req.Label))
	if req.Action == "compare" {
		if !atomLabelPattern.MatchString(label) || len(req.Results) == 0 || len(req.Results) > 100 || (req.Scheme != "Mulliken" && req.Scheme != "Loewdin") {
			fail(w, 400, "라벨, 방법 및 완료 결과를 확인하세요")
			return
		}
		var rows []atomLabelRow
		for _, ref := range req.Results {
			s, err := a.queue.atomStage(ref)
			if err != nil {
				rows = append(rows, atomLabelRow{Job: ref.Job, Stage: ref.Stage, Status: err.Error()})
				continue
			}
			rows = append(rows, compareAtomLabel(s, label, req.Scheme))
		}
		respond(w, 200, rows)
		return
	}
	ref, err := a.queue.atomStage(req.Reference)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	target, err := a.queue.atomStage(req.Target)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	switch req.Action {
	case "inspect":
		candidates, err := atomCandidates(ref.XYZ, target.XYZ, req.ReferenceIndex)
		note := ref.OrderWarning + " " + target.OrderWarning
		if err != nil {
			note += " 결합 그래프 후보를 비교할 수 없습니다. 수동으로 대응을 확인하세요."
		} else if len(candidates) > 1 {
			note += " 동일한 점수의 후보가 여러 개입니다."
		}
		respond(w, 200, map[string]any{"referenceAtoms": ref.Atoms, "targetAtoms": target.Atoms, "referenceSHA": ref.EvidenceSHA, "targetSHA": target.EvidenceSHA, "candidates": candidates, "note": note})
	case "save":
		if !atomLabelPattern.MatchString(label) || req.ReferenceSHA != ref.EvidenceSHA || req.TargetSHA != target.EvidenceSHA {
			fail(w, 409, "라벨 또는 검토한 구조가 변경되었습니다")
			return
		}
		if err := a.queue.storeAtomLabels(ref, target, req.ReferenceIndex, req.TargetIndex, label); err != nil {
			fail(w, 400, err.Error())
			return
		}
		respond(w, 200, map[string]bool{"ok": true})
	default:
		fail(w, 400, "지원하지 않는 매핑 작업입니다")
	}
}
