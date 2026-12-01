package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type stageIntegrity struct {
	folder    string
	inputs    map[string][32]byte
	generated map[string][32]byte
}

type stageArtifactReceipt struct {
	Producer   string              `json:"producer"`
	RecordedAt time.Time           `json:"recordedAt"`
	Inputs     map[string][32]byte `json:"inputs"`
	Outputs    map[string][32]byte `json:"outputs"`
}

func newStageIntegrity(folder string, files []JobFile) *stageIntegrity {
	state := &stageIntegrity{folder: folder, inputs: map[string][32]byte{}, generated: map[string][32]byte{}}
	for _, file := range files {
		state.inputs[strings.ToLower(file.Name)] = sha256.Sum256(file.bytes())
	}
	return state
}

func (s *stageIntegrity) dependencies(stage Stage) (map[string][32]byte, error) {
	input, err := os.ReadFile(filepath.Join(s.folder, stage.Input))
	if err != nil {
		return nil, err
	}
	references, err := stageReferences(string(input))
	if err != nil {
		return nil, err
	}
	verified := map[string][32]byte{}
	for _, name := range append([]string{stage.Input, stage.Source, stage.EndSource}, references...) {
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		want, ok := s.inputs[key]
		if !ok {
			want, ok = s.generated[key]
		}
		if !ok {
			return nil, fmt.Errorf("%s: 선행 단계에서 검증된 입력 파일이 없습니다", name)
		}
		got, err := hashHATArtifact(s.folder, name)
		if err != nil {
			return nil, fmt.Errorf("%s: 입력 파일 검사 실패: %w", name, err)
		}
		if got != want {
			return nil, fmt.Errorf("%s: 승인한 최종 INP, 참조 파일 또는 검증된 산출물과 다릅니다. 다시 검토하세요", name)
		}
		verified[key] = got
	}
	return verified, nil
}

func (s *stageIntegrity) check(stage Stage, _ bool) error {
	_, err := s.dependencies(stage)
	return err
}

func (s *stageIntegrity) record(stage Stage, triplet, resumed bool) error {
	receipt := filepath.Join(s.folder, stage.Input+".artifacts.json")
	geometry := strings.ToLower(stageGeometry(stage))
	legacy := map[string]bool{geometry: geometry != ""}
	if triplet && stage.Input == "step2_triplet.inp" {
		legacy["step2_triplet.gbw"] = true
	}
	inputs, err := s.dependencies(stage)
	if err != nil {
		return err
	}
	if resumed {
		raw, err := os.ReadFile(receipt)
		if os.IsNotExist(err) {
			// Earlier Queue versions did not write receipts for all stages.
			// Only the legacy stage validator's XYZ and Triplet GBW are known.
			for name, required := range legacy {
				if !required {
					continue
				}
				path := name
				if name == geometry {
					path = stageGeometry(stage)
				}
				digest, err := hashHATArtifact(s.folder, path)
				if err != nil {
					return err
				}
				s.generated[name] = digest
			}
			return nil
		}
		if err != nil {
			return err
		}
		var saved stageArtifactReceipt
		if err := json.Unmarshal(raw, &saved); err != nil {
			return err
		}
		if saved.Producer == "" {
			if err := json.Unmarshal(raw, &saved.Outputs); err != nil {
				return err
			}
			for name := range saved.Outputs {
				if !legacy[name] {
					return fmt.Errorf("%s: 알 수 없는 레거시 산출물 %s", stage.Name, name)
				}
			}
		} else {
			if saved.Producer != stage.Input || saved.RecordedAt.IsZero() || len(saved.Inputs) != len(inputs) {
				return fmt.Errorf("%s: 산출물 기록의 선행 단계가 다릅니다", stage.Name)
			}
			for name, digest := range inputs {
				if saved.Inputs[name] != digest {
					return fmt.Errorf("%s: 산출물에 기록된 계산 조건 %s가 다릅니다", stage.Name, name)
				}
			}
		}
		for name, digest := range saved.Outputs {
			path := name
			if saved.Producer == "" && name == geometry {
				path = stageGeometry(stage)
			}
			got, err := hashHATArtifact(s.folder, path)
			if err != nil || got != digest {
				return fmt.Errorf("%s: 검증 후 산출물 %s가 변경 또는 제거되었습니다", stage.Name, name)
			}
			s.generated[strings.ToLower(name)] = digest
		}
		return nil
	}

	stem := strings.ToLower(stageStem(stage.Input))
	files, err := os.ReadDir(s.folder)
	if err != nil {
		return err
	}
	outputs := map[string][32]byte{}
	for _, file := range files {
		name := strings.ToLower(file.Name())
		cube := stageCube(name, stem)
		if name != geometry && name != stem+".gbw" && name != stem+".hess" && name != stem+".out" && !cube {
			continue
		}
		if _, supplied := s.inputs[name]; supplied {
			return fmt.Errorf("승인 파일과 산출물 경로가 충돌합니다: %s", name)
		}
		digest, err := hashHATArtifact(s.folder, file.Name())
		if err != nil {
			return err
		}
		outputs[file.Name()] = digest
	}
	for name, digest := range outputs {
		s.generated[strings.ToLower(name)] = digest
	}
	for name, required := range legacy {
		if digest, exists := s.generated[name]; required && (!exists || digest == ([32]byte{})) {
			return fmt.Errorf("필수 산출물이 없습니다: %s", name)
		}
	}
	raw, err := json.MarshalIndent(stageArtifactReceipt{Producer: stage.Input, RecordedAt: time.Now().UTC(), Inputs: inputs, Outputs: outputs}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(receipt, raw, 0600)
}

type approvedFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

func approvedReferences(files []JobFile) []approvedFile {
	var refs []approvedFile
	for _, file := range files {
		if strings.EqualFold(filepath.Ext(file.Name), ".inp") {
			continue
		}
		digest := sha256.Sum256(file.bytes())
		refs = append(refs, approvedFile{file.Name, hex.EncodeToString(digest[:])})
	}
	return refs
}
