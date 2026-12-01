package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type queueProject struct {
	Name     string `json:"name,omitempty"`
	Tags     string `json:"tags,omitempty"`
	Note     string `json:"note,omitempty"`
	Favorite bool   `json:"favorite,omitempty"`
}

func (q *JobQueue) saveProjectMetadata(id string, project queueProject) error {
	project.Name = strings.TrimSpace(project.Name)
	project.Tags = strings.TrimSpace(project.Tags)
	project.Note = strings.TrimSpace(project.Note)
	if len(project.Name) > 480 || len(project.Tags) > 960 || len(project.Note) > 8000 {
		return fmt.Errorf("프로젝트 이름, 태그 또는 메모가 너무 깁니다")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, job := range q.Jobs {
		if job.ID != id {
			continue
		}
		old := job.Project
		if project == (queueProject{}) {
			job.Project = nil
		} else {
			job.Project = &project
		}
		err := q.saveLocked()
		if err != nil {
			job.Project = old
		}
		return err
	}
	return fmt.Errorf("Queue에서 선택 작업을 찾을 수 없습니다")
}

func (q *JobQueue) projectRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, 405, "Method not allowed")
		return
	}
	var req struct {
		ID      string       `json:"id"`
		Project queueProject `json:"project"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		fail(w, 400, "프로젝트 입력을 확인하세요")
		return
	}
	if err := q.saveProjectMetadata(req.ID, req.Project); err != nil {
		fail(w, 400, err.Error())
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}
