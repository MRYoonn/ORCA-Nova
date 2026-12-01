package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestQueueReviewedInputsMatchSavedAndExecutedFiles(t *testing.T) {
	q := mockQueue(t)
	t.Setenv("ORCA_NOVA_RECORD_INPUT", "1")
	q.app.token = "token"
	var budget atomic.Int32
	budget.Store(8000)
	q.resourceProbe = func() resourceSystem { return resourceSystem{CPU: 1, Supported: true, BudgetMB: int(budget.Load())} }
	neutral, anion := resourceTestRequest("neutral"), resourceTestRequest("radical anion")
	for i := 1; i < len(anion.Files); i++ {
		anion.Files[i].Content = strings.ReplaceAll(anion.Files[i].Content, "0 1 ", "-1 2 ")
	}
	anion.Files[1].Content = strings.Replace(anion.Files[1].Content, "! PBE0 def2-SVP Opt", "! UKS M06-2X def2-TZVP Opt TightOpt CPCM(water)", 1) + "\n# manual parameter edit\n"
	anion.Files[1].Content = strings.Replace(anion.Files[1].Content, "%pal\n  nprocs 8\nend", "%pal nprocs 8 end # original PAL8", 1)
	anion.Files[1].Content = strings.Replace(anion.Files[1].Content, "%maxcore 2500", "%maxcore 2500 # keep this annotation", 1)
	payload := queueSubmitRequest{Jobs: []RunRequest{neutral, anion}, Limits: QueueLimits{1, 1, 128}, Review: true}
	payload.Auto = &struct {
		Eligible []bool `json:"eligible"`
	}{Eligible: []bool{true, true}}
	send := func(path string, value queueSubmitRequest) *httptest.ResponseRecorder {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, path+"?session=token", bytes.NewReader(data))
		r.Header.Set("X-ORCA-Session", "token")
		w := httptest.NewRecorder()
		q.app.guard(q.app.route)(w, r)
		return w
	}
	w := send("/api/queue/preflight", payload)
	var approved struct {
		OK       bool
		Approval string
		Preview  []queuePreviewJob
	}
	if err := json.Unmarshal(w.Body.Bytes(), &approved); err != nil || w.Code != 200 || !approved.OK || approved.Approval == "" || len(approved.Preview) != 2 {
		t.Fatalf("preview failed: %d %s (%v)", w.Code, w.Body.String(), err)
	}
	after := approved.Preview[1].Files[0].Content
	for _, want := range []string{"M062X", "TightOpt", "CPCM(water)", "-1 2 mol.xyz", "# manual parameter edit", "nprocs 1 end # original PAL8", "%maxcore 6400 # keep this annotation"} {
		if !strings.Contains(after, want) {
			t.Errorf("preview missing %q: %s", want, after)
		}
	}
	if w = send("/api/queue", payload); w.Code != 409 {
		t.Fatalf("unapproved submit: %d %s", w.Code, w.Body.String())
	}
	payload.Approval = approved.Approval
	payload.Jobs[1].Label = "changed after review"
	if w = send("/api/queue", payload); w.Code != 409 {
		t.Fatalf("stale submit: %d %s", w.Code, w.Body.String())
	}
	payload.Jobs[1].Label = "radical anion"
	budget.Store(3000)
	if w = send("/api/queue", payload); w.Code != 200 {
		t.Fatalf("approved submit: %d %s", w.Code, w.Body.String())
	}
	q.mu.Lock()
	waiting := len(q.Jobs) == 2 && q.Jobs[0].State == "Pending" && q.Jobs[1].State == "Pending" && q.Jobs[0].Job == nil
	q.mu.Unlock()
	if !waiting {
		t.Fatal("reduced RAM caused reviewed files to run or be silently replanned")
	}
	budget.Store(10000)
	q.mu.Lock()
	q.dispatchLocked()
	q.mu.Unlock()
	waitQueue(t, q, func(jobs []*QueueEntry) bool { return jobs[0].State == "Completed" && jobs[1].State == "Completed" })
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, entry := range q.Jobs {
		for _, file := range approved.Preview[i].Files {
			for _, name := range []string{file.Name, file.Name + ".executed"} {
				got, err := os.ReadFile(filepath.Join(entry.Job.Folder, name))
				if err != nil || string(got) != file.Content {
					t.Fatalf("%s / %s differs from preview: %s (%v)", entry.Label, name, got, err)
				}
			}
		}
	}
}

func TestReviewedInputDiskChangeFailsBeforeLaunch(t *testing.T) {
	req := resourceTestRequest("reviewed")
	folder := t.TempDir()
	for _, f := range req.Files {
		if err := os.WriteFile(filepath.Join(folder, f.Name), []byte(f.Content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	job := &Job{Folder: folder, State: "running"}
	path := filepath.Join(folder, req.Stages[0].Input)
	if err := os.WriteFile(path, []byte("different from approved"), 0600); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	app.runJob(context.Background(), "must-not-be-launched", req, job)
	if job.State != "failed" || !strings.Contains(job.Message, "승인한 최종 INP") {
		t.Fatalf("expected reviewed input error, got %+v", job)
	}
	if _, err := os.Stat(filepath.Join(folder, "first.out")); !os.IsNotExist(err) {
		t.Fatal("ORCA run began despite input mismatch")
	}
}

func TestReviewedEngineMutationStopsBeforeLaunch(t *testing.T) {
	req := resourceTestRequest("engine integrity")
	folder := t.TempDir()
	for _, file := range req.Files {
		if err := os.WriteFile(filepath.Join(folder, file.Name), file.bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	engine := filepath.Join(folder, "orca-test.exe")
	if err := os.WriteFile(engine, []byte("mock version one"), 0600); err != nil {
		t.Fatal(err)
	}
	approved, err := identifyEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(engine, []byte("mock version two"), 0600); err != nil {
		t.Fatal(err)
	}
	job := &Job{Folder: folder, State: "running"}
	app := &App{reviewedEngine: approved}
	app.runJob(context.Background(), engine, req, job)
	if job.State != "failed" || !strings.Contains(job.Message, "ORCA 실행 파일이 변경") {
		t.Fatal(job)
	}
	if _, err := os.Stat(filepath.Join(folder, "first.out")); !os.IsNotExist(err) {
		t.Fatal("unreviewed executable was allowed to start")
	}
}
