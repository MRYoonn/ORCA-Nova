package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRetryFromEarlierStagePreservesPriorFolder(t *testing.T) {
	q := mockQueue(t)
	q.Limits = QueueLimits{Concurrency: 1, CPU: 1, RAMMB: 2000}
	req := smallReq("restart earlier")
	req.Files[2].Content += "# MOCK_FAIL\n"
	job := addEntry(t, q, req)
	if err := q.action("", "resume"); err != nil {
		t.Fatal(err)
	}
	waitQueue(t, q, func(es []*QueueEntry) bool { return es[0].State == "Failed" })
	if err := q.action("", "pause"); err != nil {
		t.Fatal(err)
	}
	old := job.Job.Folder
	first := req.Stages[0].Input
	before, err := os.ReadFile(filepath.Join(old, first))
	if err != nil {
		t.Fatal(err)
	}
	if err := q.actionFrom(job.ID, "retry", "unknown.inp"); err == nil {
		t.Fatal("unknown stage accepted")
	}
	if err := q.actionFrom(job.ID, "retry", first); err != nil {
		t.Fatal(err)
	}
	if job.Job.Folder == old || len(job.Job.CompletedStages) != 0 {
		t.Fatal("earlier restart reused completed stage")
	}
	original, err := os.ReadFile(filepath.Join(old, first))
	if err != nil || string(before) != string(original) {
		t.Fatal("original input modified", err)
	}
	if err := os.WriteFile(filepath.Join(q.app.cfg.WorkRoot, "allow_retry"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := q.action("", "resume"); err != nil {
		t.Fatal(err)
	}
	waitQueue(t, q, func(es []*QueueEntry) bool { return es[0].State == "Completed" })
}
