package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

type batchDraftStore struct {
	mu sync.Mutex
}

func (q *JobQueue) batchDraftRoute(w http.ResponseWriter, r *http.Request) {
	q.draft.mu.Lock()
	defer q.draft.mu.Unlock()
	dir := filepath.Dir(q.path)
	path := filepath.Join(dir, "batch-draft.json")
	switch r.Method {
	case http.MethodGet:
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			respond(w, 200, map[string]any{"molecules": []any{}})
			return
		}
		if err != nil || !json.Valid(data) {
			fail(w, 500, "Batch 초안을 읽을 수 없습니다")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	case http.MethodPost:
		// An unfinished draft can contain invalid ORCA input. It is only
		// interpreted by the separate execution Preflight after user approval.
		var payload struct {
			Molecules []json.RawMessage `json:"molecules"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&payload); err != nil || payload.Molecules == nil {
			fail(w, 400, "Batch 초안 형식 또는 크기를 확인하세요")
			return
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			fail(w, 500, err.Error())
			return
		}
		temp, err := os.CreateTemp(dir, ".batch-draft-")
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		defer os.Remove(temp.Name())
		err = json.NewEncoder(temp).Encode(payload)
		closeErr := temp.Close()
		if err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Rename(temp.Name(), path)
		}
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		respond(w, 200, map[string]bool{"ok": true})
	default:
		fail(w, 405, "Method not allowed")
	}
}
