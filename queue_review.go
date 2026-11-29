package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type queueSubmitRequest struct {
	Jobs   []RunRequest `json:"jobs"`
	Limits QueueLimits  `json:"limits"`
	Auto   *struct {
		Eligible []bool `json:"eligible"`
	} `json:"auto,omitempty"`
	Append   bool   `json:"append,omitempty"`
	Review   bool   `json:"review,omitempty"`
	Approval string `json:"approval,omitempty"`
}

// A single pending review bounds memory and prevents any previous preview
// from being submitted after the user opens a new one.
type queueReview struct {
	Token       string
	Digest      [32]byte
	Jobs        []RunRequest
	Limits      QueueLimits
	Active      bool
	QueueLimits QueueLimits
	Engine      reviewedEngine
}

func (x queueSubmitRequest) fingerprint() [32]byte {
	x.Approval = ""
	data, _ := json.Marshal(x)
	return sha256.Sum256(data)
}

type queuePreviewJob struct {
	Label      string         `json:"label"`
	Stages     []Stage        `json:"stages"`
	Files      []JobFile      `json:"files"`
	References []approvedFile `json:"references,omitempty"`
}

func queuePreview(jobs []RunRequest) []queuePreviewJob {
	preview := make([]queuePreviewJob, 0, len(jobs))
	for _, job := range jobs {
		row := queuePreviewJob{Label: job.Label, Stages: job.Stages, References: approvedReferences(job.Files)}
		for _, file := range job.Files {
			if strings.EqualFold(filepath.Ext(file.Name), ".inp") {
				row.Files = append(row.Files, file)
			}
		}
		preview = append(preview, row)
	}
	return preview
}

type reviewedEngine struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func identifyEngine(path string) (reviewedEngine, error) {
	if path == "" {
		return reviewedEngine{}, fmt.Errorf("ORCA 실행 파일 경로를 먼저 저장하세요")
	}
	clean, err := filepath.Abs(path)
	if err != nil {
		return reviewedEngine{}, err
	}
	file, err := os.Open(clean)
	if err != nil {
		return reviewedEngine{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return reviewedEngine{}, err
	}
	if !info.Mode().IsRegular() {
		return reviewedEngine{}, fmt.Errorf("ORCA 실행 경로가 일반 파일이 아닙니다")
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return reviewedEngine{}, err
	}
	return reviewedEngine{clean, hex.EncodeToString(sum.Sum(nil))}, nil
}
