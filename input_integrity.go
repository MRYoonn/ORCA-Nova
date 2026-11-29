package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Inputs are bound to the request resolved by preflight. Generated artifacts
// become available only after the producing stage passes its validators.
type stageIntegrity struct {
	folder    string
	inputs    map[string][32]byte
	generated map[string][32]byte
}

func newStageIntegrity(folder string, files []JobFile) *stageIntegrity {
	state := &stageIntegrity{folder: folder, inputs: map[string][32]byte{}, generated: map[string][32]byte{}}
	for _, file := range files {
		state.inputs[strings.ToLower(file.Name)] = sha256.Sum256([]byte(file.Content))
	}
	return state
}

func (s *stageIntegrity) check(stage Stage, triplet bool) error {
	names := []string{stage.Input, stage.Source, stage.EndSource}
	if triplet && stage.Input == "step3_spin.inp" {
		names = append(names, "step2_triplet.gbw")
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		want, ok := s.inputs[key]
		if !ok {
			want, ok = s.generated[key]
		}
		if !ok {
			return fmt.Errorf("%s: 선행 단계에서 검증된 입력 파일이 없습니다", name)
		}
		got, err := hashHATArtifact(s.folder, name)
		if err != nil {
			return fmt.Errorf("%s: 입력 파일 검사 실패: %w", name, err)
		}
		if got != want {
			return fmt.Errorf("%s: 저장된 입력이 승인한 최종 INP 또는 검증된 XYZ/GBW와 다릅니다", name)
		}
	}
	return nil
}

func (s *stageIntegrity) record(stage Stage, triplet, resumed bool) error {
	files := []string{stageGeometry(stage)}
	if triplet && stage.Input == "step2_triplet.inp" {
		files = append(files, "step2_triplet.gbw")
	}
	receipt := filepath.Join(s.folder, stage.Input+".artifacts.json")
	digests := map[string][32]byte{}
	for _, file := range files {
		if file == "" {
			continue
		}
		digest, err := hashHATArtifact(s.folder, file)
		if err != nil {
			return err
		}
		digests[strings.ToLower(file)] = digest
	}
	if len(digests) == 0 {
		return nil
	}
	if resumed {
		raw, err := os.ReadFile(receipt)
		if err == nil {
			var saved map[string][32]byte
			if err := json.Unmarshal(raw, &saved); err != nil {
				return fmt.Errorf("%s: 산출물 기록 해석 실패: %w", stage.Name, err)
			}
			for name, digest := range digests {
				if saved[name] != digest {
					return fmt.Errorf("%s: 검증 후 산출물 %s가 변경되었습니다", stage.Name, name)
				}
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	for name, digest := range digests {
		s.generated[name] = digest
	}
	raw, err := json.Marshal(digests)
	if err != nil {
		return err
	}
	return os.WriteFile(receipt, raw, 0600)
}
