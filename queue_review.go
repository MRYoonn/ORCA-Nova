package main

import (
	"crypto/sha256"
	"encoding/json"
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
}

func (x queueSubmitRequest) fingerprint() [32]byte {
	x.Approval = ""
	data, _ := json.Marshal(x)
	return sha256.Sum256(data)
}

type queuePreviewJob struct {
	Label  string    `json:"label"`
	Stages []Stage   `json:"stages"`
	Files  []JobFile `json:"files"`
}

func queuePreview(jobs []RunRequest) []queuePreviewJob {
	preview := make([]queuePreviewJob, 0, len(jobs))
	for _, job := range jobs {
		row := queuePreviewJob{Label: job.Label, Stages: job.Stages}
		for _, file := range job.Files {
			if strings.EqualFold(filepath.Ext(file.Name), ".inp") {
				row.Files = append(row.Files, file)
			}
		}
		preview = append(preview, row)
	}
	return preview
}
